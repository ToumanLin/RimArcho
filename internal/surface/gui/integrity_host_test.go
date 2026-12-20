//go:build windows && amd64

package gui

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16IntegrityHost: 16 §3.5, 11 §1. The GUI verifies the selected copy,
// repairs only against the installed manifest and exposes failures without writing.
// For the offline subprocess cases compile ./testdata/verifyhelper with -c, set
// RIMARCHO_TEST_VERIFY_EXE to its path and link the GUI test with
// -ldflags "-X github.com/ToumanLin/RimArcho/internal/app.workshopDigest=<lowercase sha256>".
func TestRule16IntegrityHost(t *testing.T) {
	profile := t.TempDir()
	for _, key := range []string{"APPDATA", "LOCALAPPDATA", "USERPROFILE", "HOME"} {
		t.Setenv(key, profile)
	}
	e, api, events := fixture(t)
	e.SetManifest("1001", 17)
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "synthetic")
	root := filepath.Join(e.Workshop, "1001")
	t.Setenv("RIMARCHO_TEST_VERIFY_BASIS", root)
	file := filepath.Join(root, "integrity-test.txt")
	extra := filepath.Join(root, "untracked.txt")
	e.WriteFile(extra, "preserve")
	acf := filepath.Join(e.Steam, "steamapps", "workshop", "appworkshop_294100.acf")
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	helper := os.Getenv("RIMARCHO_TEST_VERIFY_EXE")
	if helper != "" {
		body := read(helper)
		name := fmt.Sprintf("%x.exe", sha256.Sum256([]byte(body)))
		e.WriteFile(filepath.Join(e.Home, "cache", "workshop-connector", name), body)
	}
	api.mu.Lock()
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.App.SteamSignedInID = func() uint64 { return 0 }
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		if !slices.Equal(args, []string{"state", "1001"}) {
			return "", fmt.Errorf("unexpected Steam operation: %v", args)
		}
		return "STATE 1001 5\nDONE state 1", nil
	}
	e.App.SelfVersion = "1.2.3"
	err := e.App.Store.SetMeta("cfg:network.research", app.ResearchOn)
	api.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	ix, err := locked(api, e.App.Index)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ix.ResolveOne("ws:1001")
	if err != nil {
		t.Fatal(err)
	}
	copies, err := api.ModCopies(mod.ID)
	if err != nil || copies == nil || copies.Row == nil {
		t.Fatalf("ModCopies: %v", err)
	}
	var ref string
	for _, inst := range copies.Row.Insts {
		if inst.ID == mod.ID {
			ref = inst.Ref
			if helper != "" && !slices.Contains(inst.Ops, view.OpSteamVerify) {
				t.Fatalf("missing verify action: %v; connector: %v", inst.Ops, e.App.ConnectorIssue())
			}
		}
	}
	if !strings.HasPrefix(ref, "#") || copies.Workshop[ref] != "1001" {
		t.Fatalf("selected copy: %q", ref)
	}
	run := func(t *testing.T, repair, ok bool, want, content string) {
		t.Helper()
		record := read(acf)
		line := "workshop verify " + ref
		if repair {
			line += " --repair"
		}
		initial, err := api.RunCLI(line)
		if err != nil || !initial.Running {
			t.Fatalf("start: %+v %v", initial, err)
		}
		result := waitCommand(t, api)
		if result.Sequence != initial.Sequence || (result.Code == 0) != ok || !strings.Contains(result.Output, want) {
			t.Fatalf("%s: %+v; want %q", line, result, want)
		}
		var row view.TaskRow
		for _, r := range api.Tasks().Rows {
			if r.Kind == view.TaskVerify && r.Obj == mod.DisplayName() && len(r.Items) == 1 && r.Items[0].Ref == ref && r.ID != "" {
				row = r
				break
			}
		}
		if row.ID == "" || row.Count != "1 / 1" || ok && (row.State != app.TaskDone || row.Pct != 100) ||
			!ok && (row.State != app.TaskFailed || !strings.Contains(row.Line, want) || row.Detail != strings.TrimSpace(result.Output)) {
			t.Fatalf("task: %+v", row)
		}
		if row.Items[0].Name != mod.DisplayName() || row.Items[0].Why == "" {
			t.Fatalf("missing player-facing copy result: %+v", row.Items[0])
		}
		if ok && repair && (!strings.Contains(row.Line, "Files checked: 1") || row.Line != row.Items[0].Why) {
			t.Fatalf("missing checked file count: %q", row.Line)
		}
		ev := strings.Join(ruleAPIEvents(events, 30*time.Millisecond), "\n")
		if !strings.Contains(ev, `"id":"`+row.ID+`"`) || !strings.Contains(ev, fmt.Sprintf(`"ok":%t`, ok)) {
			t.Fatalf("completion: %s", ev)
		}
		if read(file) != content || read(extra) != "preserve" || read(acf) != record {
			t.Fatalf("unexpected copy or subscription changes: %s", result.Output)
		}
	}
	t.Run("invalid-installed-manifest", func(t *testing.T) {
		e.WriteFile(file, "bad")
		e.SetManifest("1001", 0)
		defer e.SetManifest("1001", 17)
		run(t, true, false, "Steam installation or manifest not confirmed", "bad")
	})
	if helper == "" {
		t.Run("unavailable-connector", func(t *testing.T) {
			issue := e.App.ConnectorIssue()
			if issue == nil {
				t.Skip("this build has its own Connector pin")
			}
			e.WriteFile(file, "bad")
			run(t, true, false, issue.Error(), "bad")
		})
		return
	}
	t.Run("intact", func(t *testing.T) {
		e.WriteFile(file, "good")
		run(t, true, true, "no repair needed", "good")
	})
	t.Run("modified", func(t *testing.T) {
		e.WriteFile(file, "bad")
		run(t, false, true, "1 missing or changed files", "bad")
		run(t, true, true, "1 files restored and checked against manifest 17", "good")
		run(t, false, true, "matches installed manifest", "good")
	})
	t.Run("missing", func(t *testing.T) {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		run(t, true, true, "1 files restored and checked against manifest 17", "good")
	})
	t.Run("corrupt-stage", func(t *testing.T) {
		e.WriteFile(file, "reject")
		run(t, true, false, "Workshop checksum mismatch", "reject")
	})
	t.Run("manifest-drift", func(t *testing.T) {
		e.WriteFile(file, "stale")
		run(t, true, false, "installed manifest unavailable; no upgrade attempted", "stale")
	})
}
