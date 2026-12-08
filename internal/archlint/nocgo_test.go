package archlint

import (
	"errors"
	"go/build"
	"path/filepath"
	"testing"
)

// TestArchGUINotInNoCgoLinuxBuild (17 §5): with cgo off, GOOS=linux go build ./... passes because
// the GUI package and its spikes carry //go:build windows || cgo; a GUI file without it is
// compiled alone there and fails (undefined: API).
func TestArchGUINotInNoCgoLinuxBuild(t *testing.T) {
	root, _ := repoRoot(t)
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled = "linux", "amd64", false
	for _, dir := range []string{"internal/surface/gui"} {
		p, err := ctx.ImportDir(filepath.Join(root, filepath.FromSlash(dir)), 0)
		var none *build.NoGoError
		if errors.As(err, &none) {
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		if len(p.GoFiles) > 0 {
			t.Errorf("%s: compiled on linux without cgo; add //go:build windows || cgo to %v", dir, p.GoFiles)
		}
	}
}
