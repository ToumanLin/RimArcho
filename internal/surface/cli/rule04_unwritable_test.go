package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule04UnwritableDataFolderMessage: 04 §4 (GitHub #114): when the data folder, or a file
// in it, cannot be created or written, the box names the folder, the usual causes (security
// software, the folder's permissions) and what to do, with the original error last. That
// covers a refused mkdir, of the folder or a parent it needs, and SQLite's "unable to open
// database file (14)". When Windows runs RimArcho with low rights, permissions and security
// software are not it: the box names RimArcho's own folder and offers to take the mark off its
// programs, then says how that went (#125). Data of a newer RimArcho: the box says the data is
// safe and where the newest version is.
// A refusal anywhere else and every other error keep the plain text.
func TestRule04UnwritableDataFolderMessage(t *testing.T) {
	t.Setenv("ARCHO_LANG", "en")
	old := showOpenError
	oldLow := lowRights
	defer func() { showOpenError, lowRights = old, oldLow; view.SetLang("en") }()
	lowRights = func() bool { return false }
	var text string
	showOpenError = func(_, te string) { text = te }
	home := filepath.Join(t.TempDir(), "Roaming", "RimArcho")
	box := func(err error) string {
		text = ""
		(&upgradeReport{window: true, dbPath: filepath.Join(home, "archo.db")}).openFailed(err)
		return text
	}

	// SQLite cannot open the file: a folder is in its place
	if err := os.MkdirAll(filepath.Join(home, "archo.db"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, cantOpen := app.Open(home)
	if cantOpen == nil || !strings.Contains(cantOpen.Error(), "(14)") {
		t.Fatalf("open: %v", cantOpen)
	}
	denied := func(op, path string) error { return &fs.PathError{Op: op, Path: path, Err: fs.ErrPermission} }
	for name, err := range map[string]error{
		"mkdir":        denied("mkdir", home),
		"mkdir parent": denied("mkdir", filepath.Dir(home)),
		"file":         denied("open", filepath.Join(home, "config.toml")),
		"rename":       &os.LinkError{Op: "rename", Old: filepath.Join(home, "a"), New: filepath.Join(home, "b"), Err: fs.ErrPermission},
		"SQLite":       cantOpen,
	} {
		got := box(err)
		for _, want := range []string{"could not write to its data folder:\n" + home + "\n", "security software", "permissions"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: no %q in %q", name, want, got)
			}
		}
		if !strings.HasSuffix(got, "Original error: "+err.Error()) {
			t.Errorf("%s: the original error is not last in %q", name, got)
		}
	}
	lowRights = func() bool { return true }
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	oldAsk, oldRepair, oldInfo := askRepair, repairRights, showInfo
	defer func() { askRepair, repairRights, showInfo = oldAsk, oldRepair, oldInfo }()
	asked, yes, repaired := "", false, 0
	var repairErr error
	askRepair = func(_, te string) bool { asked = te; return yes }
	repairRights = func(string) error { repaired++; return repairErr }
	showInfo = func(_, te string) { text = te }
	if said := box(cantOpen); said != "" || repaired != 0 {
		t.Errorf("answered No: %q, %d repairs", said, repaired)
	}
	yes = true
	if said := box(cantOpen); !strings.Contains(said, "Start RimArcho again") || repaired != 1 {
		t.Errorf("repaired: %q, %d repairs", said, repaired)
	}
	repairErr = errors.New("cancelled")
	if said := box(cantOpen); !strings.Contains(said, "could not be removed") || !strings.HasSuffix(said, "cancelled") {
		t.Errorf("not repaired: %q", said)
	}
	if said := box(&store.ErrNewerSchema{Have: 52, Max: 50}); !strings.Contains(said, "are safe") || !strings.Contains(said, "/releases") || !strings.Contains(said, "schema 52") {
		t.Errorf("newer data: %q", said)
	}
	got := asked
	for _, want := range []string{home, "low rights", filepath.Dir(exe), "permission", "Original error: " + cantOpen.Error()} {
		if !strings.Contains(got, want) {
			t.Errorf("low rights: no %q in %q", want, got)
		}
	}
	if strings.Contains(got, "security software") {
		t.Errorf("low rights: still blames security software: %q", got)
	}
	for name, err := range map[string]error{
		"elsewhere":    denied("open", filepath.Join(filepath.Dir(home), "Other", "x")),
		"parent file":  denied("open", filepath.Dir(home)),
		"other reason": &fs.PathError{Op: "mkdir", Path: home, Err: errors.New("the disk is full")},
		"schema":       errors.New("store: unsupported schema version 99 (want 29)"),
	} {
		if got := box(err); got != "RimArcho could not open its database:\n"+err.Error() {
			t.Errorf("%s: %q", name, got)
		}
	}
}
