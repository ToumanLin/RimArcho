package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §8.1: `archo gui` hands over to the GUI program next to it (RimArcho.exe on Windows) and
// returns at once; the GUI gets the same Game Config (--env) and data folder (RIMARCHO_HOME).
// Without a sibling there is no hand-over.
func TestRule168GUIHandOver(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the hand-over script is a Windows batch file")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if got := guiSibling(); got != "" {
		t.Fatalf("no RimArcho.exe beside the test binary, yet guiSibling = %q", got)
	}
	sib := filepath.Join(filepath.Dir(exe), guiProgram(runtime.GOOS))
	if err := os.WriteFile(sib, []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(sib) })
	if got := guiSibling(); !strings.EqualFold(got, sib) {
		t.Fatalf("guiSibling = %q, want %q", got, sib)
	}

	dir := t.TempDir()
	out := filepath.Join(dir, "out.txt")
	bat := filepath.Join(dir, "gui.bat")
	script := "@echo off\r\n>\"" + out + ".tmp\" echo %*^|%RIMARCHO_HOME%\r\nmove /y \"" + out + ".tmp\" \"" + out + "\" >nul\r\n"
	if err := os.WriteFile(bat, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(dir, "home")
	if err := handOver(&app.App{EnvName: "g1", Home: home}, bat); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, err := os.ReadFile(out)
		if err == nil {
			if got, want := strings.TrimSpace(string(b)), "--env g1|"+home; got != want {
				t.Fatalf("the GUI got %q, want %q", got, want)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the GUI program never ran")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// 16 §8.1 (04 §4): a database upgrade that ends within 300 ms shows nothing; a longer one
// writes its progress to stderr (CLI, TUI before it takes the terminal) and how it ended.
func TestRule168UpgradeProgressOnStderr(t *testing.T) {
	view.SetLang("en")
	dir := t.TempDir()
	// The quick case runs on synctest's clock: a loaded runner (CI's race job) once took
	// 0.4 s of real time for 150 ms of sleeps.
	synctest.Test(t, func(t *testing.T) {
		var quick strings.Builder
		u := &upgradeReport{dbPath: filepath.Join(dir, "archo.db"), stderr: &quick}
		u.progress(store.UpgradeProgress{From: 1, To: 2, Done: 1, Total: 2})
		time.Sleep(150 * time.Millisecond) // past the first redraw tick (100 ms), under 300 ms
		u.finish(true)
		if quick.Len() != 0 {
			t.Fatalf("a quick upgrade printed %q", quick.String())
		}
	})

	var slow strings.Builder
	u := &upgradeReport{dbPath: filepath.Join(t.TempDir(), "archo.db"), stderr: &slow}
	u.progress(store.UpgradeProgress{From: 1, To: 2, Done: 1, Total: 2})
	u.mu.Lock()
	u.started = time.Now().Add(-upgradeShowAfter - time.Millisecond)
	u.mu.Unlock()
	deadline := time.Now().Add(2 * time.Second)
	for {
		u.mu.Lock()
		printed := u.printed
		u.mu.Unlock()
		if printed || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	u.finish(true)
	s := slow.String()
	if !strings.Contains(s, "Upgrading the RimArcho database (schema 1 → 2)") || !strings.Contains(s, "The database was upgraded in") {
		t.Fatalf("a long upgrade printed %q", s)
	}
}
