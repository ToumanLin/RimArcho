package selfupdate

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// 17 §5.1: an update leaves no quarantine attribute on the new bundle, so Gatekeeper does
// not stop the restarted program; ClearQuarantine walks the whole bundle.
func TestClearQuarantine(t *testing.T) {
	root := filepath.Join(t.TempDir(), MacBundle)
	exe := filepath.Join(root, "Contents", "MacOS", "archo")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("archo"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{root, exe} {
		if err := unix.Setxattr(p, QuarantineAttr, []byte("0083;00000000;Safari;"), 0); err != nil {
			t.Skip("cannot set extended attributes here:", err)
		}
	}
	if !Quarantined(root) || !Quarantined(exe) {
		t.Fatal("attribute not set")
	}
	if err := ClearQuarantine(root); err != nil {
		t.Fatal(err)
	}
	if Quarantined(root) || Quarantined(exe) {
		t.Fatal("quarantine left")
	}
	if err := ClearQuarantine(root); err != nil { // nothing left to remove
		t.Fatal(err)
	}
}
