package selfupdate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func swapFixture(t *testing.T) (program, stage, old string, original, staged map[string]string) {
	t.Helper()
	program = t.TempDir()
	stage, old = filepath.Join(program, "stage"), filepath.Join(program, "old")
	original = map[string]string{Files[0]: "old command", "README.md": "old readme", "monitor/old.txt": "old monitor"}
	if slices.Contains(Files, "RimArcho.exe") {
		original["RimArcho.exe"] = "old gui"
	}
	staged = make(map[string]string)
	for _, name := range Files {
		if name == "monitor" || name == "skills" {
			staged[name+"/new.txt"] = "new " + name
		} else {
			staged[name] = "new " + name
		}
	}
	writeTree(t, program, original)
	writeTree(t, stage, staged)
	return
}

func TestApplyRollback(t *testing.T) {
	program, stage, old, original, staged := swapFixture(t)
	s, err := Apply(program, stage, old)
	if err != nil {
		t.Fatal(err)
	}
	if s.Program != program || s.Stage != stage || s.Old != old {
		t.Fatalf("wrong swap paths: %+v", s)
	}
	wantInstalled := make(map[string]string)
	for name, data := range staged {
		wantInstalled[name] = data
	}
	for name, data := range original {
		wantInstalled["old/"+name] = data
	}
	if !equalTrees(tree(t, program), wantInstalled) || !equalTrees(tree(t, old), original) || len(tree(t, stage)) != 0 {
		t.Fatal("Apply did not install staged files and preserve originals")
	}
	if err := s.Rollback(); err != nil {
		t.Fatal(err)
	}
	wantRolledBack := make(map[string]string)
	for name, data := range original {
		wantRolledBack[name] = data
	}
	for name, data := range staged {
		wantRolledBack["stage/"+name] = data
	}
	if !equalTrees(tree(t, program), wantRolledBack) || !equalTrees(tree(t, stage), staged) {
		t.Fatal("Rollback did not restore original files and complete stage")
	}
	if err := s.Rollback(); err != nil {
		t.Fatalf("second Rollback: %v", err)
	}
}

func TestApplyRenameFailure(t *testing.T) {
	// Exercise every forward rename, including the specifically required fourth call.
	for failAt := 1; failAt <= 10; failAt++ {
		t.Run(string(rune('a'+failAt-1)), func(t *testing.T) {
			program, stage, old, _, staged := swapFixture(t)
			before := tree(t, program)
			originalRename := rename
			t.Cleanup(func() { rename = originalRename })
			calls := 0
			injected := errors.New("injected rename failure")
			rename = func(from, to string) error {
				calls++
				if calls == failAt {
					return injected
				}
				return os.Rename(from, to)
			}
			s, err := Apply(program, stage, old)
			if err == nil {
				// Non-Windows has fewer forward moves than Windows.
				if calls >= failAt {
					t.Fatalf("injected error lost on call %d", failAt)
				}
				rename = originalRename
				if err := s.Rollback(); err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, injected) || s != nil {
				t.Fatalf("Apply = %+v, %v", s, err)
			}
			if !equalTrees(tree(t, program), before) || !equalTrees(tree(t, stage), staged) {
				t.Fatalf("failure on call %d did not restore original trees", failAt)
			}
		})
	}
}

func TestApplyAbsentEntries(t *testing.T) {
	program := t.TempDir()
	stage, old := filepath.Join(program, "stage"), filepath.Join(program, "old")
	original := map[string]string{Files[0]: "old", "monitor/old.txt": "keep", "custom.txt": "keep custom"}
	writeTree(t, program, original)
	writeTree(t, stage, map[string]string{Files[0]: "new"})
	s, err := Apply(program, stage, old)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"monitor/old.txt": "keep", "custom.txt": "keep custom", Files[0]: "new"} {
		got, err := os.ReadFile(filepath.Join(program, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, %v", name, got, err)
		}
	}
	if err := s.Rollback(); err != nil {
		t.Fatal(err)
	}
}

func TestApplyExistingOld(t *testing.T) {
	program, stage, old, _, _ := swapFixture(t)
	writeTree(t, old, map[string]string{"sentinel": "keep"})
	before := tree(t, program)
	if _, err := Apply(program, stage, old); err == nil {
		t.Fatal("accepted existing backup directory")
	}
	if !equalTrees(tree(t, program), before) {
		t.Fatal("existing backup or installation changed")
	}
}

func TestRollbackContinuesAndJoinsErrors(t *testing.T) {
	program, stage, old, _, _ := swapFixture(t)
	before := tree(t, program)
	s, err := Apply(program, stage, old)
	if err != nil {
		t.Fatal(err)
	}
	originalRename := rename
	t.Cleanup(func() { rename = originalRename })
	first, second := errors.New("first undo failure"), errors.New("second undo failure")
	calls := 0
	rename = func(from, to string) error {
		calls++
		if calls == 1 {
			return first
		}
		if calls == 2 {
			return second
		}
		return os.Rename(from, to)
	}
	err = s.Rollback()
	if !errors.Is(err, first) || !errors.Is(err, second) || calls <= 2 {
		t.Fatalf("Rollback = %v, calls = %d", err, calls)
	}
	rename = originalRename
	if err := s.Rollback(); err != nil {
		t.Fatalf("retry Rollback: %v", err)
	}
	if !equalTrees(tree(t, program), before) {
		t.Fatal("retry did not restore all bytes")
	}
}

func TestApplyJoinsUndoError(t *testing.T) {
	program, stage, old, _, _ := swapFixture(t)
	originalRename := rename
	t.Cleanup(func() { rename = originalRename })
	forward, undo := errors.New("forward rename failure"), errors.New("undo rename failure")
	calls := 0
	rename = func(from, to string) error {
		calls++
		if calls == 4 {
			return forward
		}
		if calls == 5 {
			return undo
		}
		return os.Rename(from, to)
	}
	_, err := Apply(program, stage, old)
	if !errors.Is(err, forward) || !errors.Is(err, undo) || calls <= 5 {
		t.Fatalf("Apply = %v, calls = %d", err, calls)
	}
	var half *NotRestored
	if !errors.As(err, &half) {
		t.Fatal("a rollback that failed is not told from one that worked")
	}
}

// 17 §5.1: a program folder that takes no new file (its permission changed during the
// download) refuses the update before anything moves, so "unchanged" is true.
func TestApplyUnwritableProgram(t *testing.T) {
	program, stage, old, _, staged := swapFixture(t)
	before := tree(t, program)
	denyNewFiles(t, program)
	s, err := Apply(program, stage, old)
	var half *NotRestored
	if err == nil || s != nil || errors.As(err, &half) {
		t.Fatalf("Apply = %+v, %v", s, err)
	}
	if !equalTrees(tree(t, program), before) || !equalTrees(tree(t, stage), staged) {
		t.Fatal("files moved")
	}
}

// killAt runs f in a goroutine that ends at the n-th rename, before it happens, as a
// killed process would: nothing after that point runs, no defer touches the files.
func killAt(t *testing.T, n int, f func()) (killed bool) {
	t.Helper()
	originalRename := rename
	t.Cleanup(func() { rename = originalRename })
	calls := 0
	rename = func(from, to string) error {
		calls++
		if calls == n {
			killed = true
			runtime.Goexit()
		}
		return os.Rename(from, to)
	}
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	<-done
	rename = originalRename
	return killed
}

func TestResumeAfterKill(t *testing.T) {
	// Every point of the forward renames, then every point of the rollback.
	for n := 1; n <= 20; n++ {
		for _, then := range []string{"forward", "back"} {
			t.Run(fmt.Sprintf("rename %d %s", n, then), func(t *testing.T) {
				program, stage, old, original, staged := swapFixture(t)
				before := tree(t, program)
				journal := filepath.Join(program, "swap.json")
				if !killAt(t, n, func() { ApplyRecorded(program, stage, old, journal, "9.9.9") }) {
					t.Skip("fewer renames")
				}
				s, state, err := Resume(journal)
				if err != nil || state != SwapReplacing || s.Version != "9.9.9" {
					t.Fatal(s, state, err)
				}
				want := make(map[string]string)
				for name, data := range staged {
					want[name] = data
				}
				for name, data := range original {
					want["old/"+name] = data
				}
				want["swap.json"] = "" // compared by name only below
				got := tree(t, program)
				if _, ok := got["swap.json"]; !ok {
					t.Fatal("journal removed before Commit")
				}
				got["swap.json"] = ""
				if !equalTrees(got, want) {
					t.Fatalf("Resume did not finish the swap: %v", got)
				}
				if then == "forward" {
					if err := s.Commit(); err != nil {
						t.Fatal(err)
					}
					if _, err := os.Stat(journal); !os.IsNotExist(err) {
						t.Fatal("journal kept after Commit", err)
					}
					return
				}
				if err := s.Rollback(); err != nil {
					t.Fatal(err)
				}
				if !equalTrees(tree(t, program), mergeStage(before, staged)) {
					t.Fatal("Rollback after Resume did not restore the installation")
				}
				if _, err := os.Stat(journal); !os.IsNotExist(err) {
					t.Fatal("journal kept after Rollback", err)
				}
			})
		}
	}
}

func TestResumeAfterKillDuringRollback(t *testing.T) {
	for n := 1; n <= 10; n++ {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			program, stage, old, _, staged := swapFixture(t)
			before := tree(t, program)
			journal := filepath.Join(program, "swap.json")
			s, err := ApplyRecorded(program, stage, old, journal, "9.9.9")
			if err != nil {
				t.Fatal(err)
			}
			if !killAt(t, n, func() { s.Rollback() }) {
				t.Skip("fewer renames")
			}
			r, state, err := Resume(journal)
			if err != nil || state != SwapRollingBack {
				t.Fatal(state, err)
			}
			if err := r.Rollback(); err != nil {
				t.Fatal(err)
			}
			if !equalTrees(tree(t, program), mergeStage(before, staged)) {
				t.Fatal("interrupted rollback not finished")
			}
		})
	}
}

func TestResumeWithoutJournal(t *testing.T) {
	s, state, err := Resume(filepath.Join(t.TempDir(), "swap.json"))
	if s != nil || state != "" || err != nil {
		t.Fatal(s, state, err)
	}
}

// mergeStage is the program tree with the staged files back under stage/.
func mergeStage(program, staged map[string]string) map[string]string {
	out := make(map[string]string)
	for name, data := range program {
		out[name] = data
	}
	for name, data := range staged {
		out["stage/"+name] = data
	}
	return out
}

// A release may add and drop top-level entries (17 §5.1): ApplyRelease installs whatever
// the stage has, moves aside the previous release's entries it lacks, and leaves files the
// player put there.
func TestApplyReleaseAddsAndDropsEntries(t *testing.T) {
	program := t.TempDir()
	writeTree(t, program, map[string]string{Files[0]: "old command", "CHANGELOG.md": "old log", "notes.txt": "player's"})
	install := func(version string, staged map[string]string) *Swap {
		t.Helper()
		stage, old := filepath.Join(t.TempDir(), "stage"), filepath.Join(t.TempDir(), "old")
		writeTree(t, stage, staged)
		s, err := ApplyRelease(program, stage, old, filepath.Join(t.TempDir(), "swap.json"), version)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(program, name))
		if err != nil {
			return ""
		}
		return string(b)
	}

	// Rollback puts the dropped entry back and records nothing.
	s := install("1.1.0", map[string]string{Files[0]: "new command", "tools/x.txt": "tool"})
	if read("CHANGELOG.md") != "" || read("tools/x.txt") != "tool" {
		t.Fatal("entries not swapped")
	}
	if err := s.Rollback(); err != nil {
		t.Fatal(err)
	}
	if read("CHANGELOG.md") != "old log" || read("tools/x.txt") != "" || read(Files[0]) != "old command" {
		t.Fatal("rollback did not restore", read("CHANGELOG.md"), read(Files[0]))
	}
	if _, err := os.Stat(ManifestPath(program)); !os.IsNotExist(err) {
		t.Fatal("rollback recorded a manifest", err)
	}

	s = install("1.1.0", map[string]string{Files[0]: "new command", "tools/x.txt": "tool"})
	if err := s.Commit(); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(Installed(program), "tools") {
		t.Fatal("added entry not recorded", Installed(program))
	}
	// The next release drops tools/, which only the record knows about.
	s = install("1.2.0", map[string]string{Files[0]: "newer command"})
	if err := s.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(program, "tools")); !os.IsNotExist(err) {
		t.Fatal("dropped entry kept", err)
	}
	if read("notes.txt") != "player's" || read(Files[0]) != "newer command" {
		t.Fatal("unrelated file touched or program not replaced")
	}
}

func TestResumeReleaseWithDroppedEntry(t *testing.T) {
	for n := 1; n <= 6; n++ {
		t.Run(fmt.Sprintf("rename %d", n), func(t *testing.T) {
			program := t.TempDir()
			writeTree(t, program, map[string]string{Files[0]: "old command", "CHANGELOG.md": "old log"})
			stage, old := filepath.Join(program, "stage"), filepath.Join(program, "old")
			writeTree(t, stage, map[string]string{Files[0]: "new command", "extra.txt": "new"})
			journal := filepath.Join(program, "swap.json")
			if !killAt(t, n, func() { ApplyRelease(program, stage, old, journal, "1.1.0") }) {
				t.Skip("fewer renames")
			}
			s, state, err := Resume(journal)
			if err != nil || state != SwapReplacing {
				t.Fatal(state, err)
			}
			if err := s.Rollback(); err != nil {
				t.Fatal(err)
			}
			got := tree(t, program)
			if got[Files[0]] != "old command" || got["CHANGELOG.md"] != "old log" || got["extra.txt"] != "" {
				t.Fatal("rollback after Resume did not restore", got)
			}
		})
	}
}
