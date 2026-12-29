package app_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// Run the same recursive deletions as the Windows script, after the database closes.
func (f *unFix) checkRefused(t *testing.T, folder, file, want string) {
	t.Helper()
	_, err := f.App.Uninstall(app.UninstallOptions{}, nil)
	if !errors.Is(err, app.ErrUninstallBlocked) || !strings.Contains(err.Error(), folder) {
		t.Errorf("expected refusal naming %s, got %v", folder, err)
	}
	f.App.Close()
	if f.after != nil {
		app.RunAfterExit(*f.after)
		t.Error("scheduled parent cleanup")
	}
	if got := readFile(t, file); got != want {
		t.Fatalf("%s changed: %q", file, got)
	}
}

// 02 §2–3: an unknown pack must survive uninstall with its saves.
func TestUninstallKeepsUnknownPack(t *testing.T) {
	for _, manifest := range []string{"{", `{"format":999}`, ""} {
		f := uninstallFixture(t)
		dir := filepath.Join(f.App.PacksDir(), "Colony")
		save := filepath.Join(dir, "userdata", "Saves", "one.rws")
		f.WriteFile(save, "colony")
		if manifest != "" {
			f.WriteFile(filepath.Join(dir, "pack.json"), manifest)
		}
		p, err := f.App.PlanUninstall(app.UninstallOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if p.Blocked() == nil || !strings.Contains(p.Problem, dir) {
			t.Errorf("preview: %q", p.Problem)
		}
		f.checkRefused(t, dir, save, "colony")
	}
}
