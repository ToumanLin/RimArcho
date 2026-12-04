package app_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// denyPackRenames makes the app's renames to into fail with access denied: the first n of
// them, or all of them when n < 0. It counts the denials.
func denyPackRenames(a *app.App, n int32, into func(to string) bool) *atomic.Int32 {
	var denied atomic.Int32
	a.RenameFunc = func(from, to string) error {
		if into(to) && (n < 0 || denied.Load() < n) {
			denied.Add(1)
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: fs.ErrPermission}
		}
		return os.Rename(from, to)
	}
	return &denied
}

// 10 §3: importing a pack archive and updating a pack (pack import --update, pack build
// --update) move the new folder through the same wait: a file held for a moment is waited
// out, one held for good is a reason in words (VM round 1.1.9 V3 bug 1).
func TestPackPlaceWaitsAtEveryCallSite(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the wait is for Windows' denied renames")
	}
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("pack", "build", "held")
	file := filepath.Join(e.Root, "held.archopack")
	e.MustRun("pack", "export", "held", file)
	dir := filepath.Join(e.App.PacksDir(), "held")
	inPack := func(to string) bool { return filepath.Dir(to) == dir } // the new mods/ and pack.json
	isPack := func(to string) bool { return to == dir }               // the whole new pack

	// pack build --update and pack import --update: the old content moves aside, the new one in
	denied := denyPackRenames(e.App, 2, inPack)
	if _, err := e.App.BuildPackWith("held", app.BuildOptions{Update: true}); err != nil || denied.Load() != 2 {
		t.Fatalf("update with a file held for a moment: %v (denied %d)", err, denied.Load())
	}
	denyPackRenames(e.App, -1, inPack)
	_, err := e.App.BuildPackWith("held", app.BuildOptions{Update: true})
	assertPackPlaceError(t, "update", err, dir)

	// pack import of a new pack
	e.App.RenameFunc = nil
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	denied = denyPackRenames(e.App, 2, isPack)
	if r, err := e.App.ImportPack(file, false); err != nil || denied.Load() != 2 || r.Dir != dir {
		t.Fatalf("import with a file held for a moment: %+v %v (denied %d)", r, err, denied.Load())
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	denyPackRenames(e.App, -1, isPack)
	_, err = e.App.ImportPack(file, false)
	assertPackPlaceError(t, "import", err, dir)
	e.App.RenameFunc = nil
}

func assertPackPlaceError(t *testing.T, what string, err error, dir string) {
	t.Helper()
	var placed *app.PackPlaceError
	if !errors.As(err, &placed) || placed.Dir != dir || !errors.Is(err, fs.ErrPermission) || !strings.HasPrefix(err.Error(), "could not move the new pack into "+dir+": ") {
		t.Fatalf("%s with a file held for good: %v", what, err)
	}
}
