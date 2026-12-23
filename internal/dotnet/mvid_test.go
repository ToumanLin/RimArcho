package dotnet

import (
	"os"
	"path/filepath"
	"testing"
)

// The module version ID is the one .NET itself reports, and tells two builds apart; a file
// that is no .NET assembly says so instead of failing.
func TestMVID(t *testing.T) {
	t.Parallel()
	bin := filepath.Join("..", "..", "testdata", "dotnet", "bin")
	if id, err := MVID(filepath.Join(bin, "api", "mod", "ApiMod.dll")); id != "7c93ec0d-cb99-4b35-b63b-5b72b2db1cc2" || err != nil {
		t.Fatalf("ApiMod.dll: %q %v", id, err)
	}
	a, _ := MVID(filepath.Join(bin, "api", "base", "BaseLib.dll"))
	b, _ := MVID(filepath.Join(bin, "api", "base-nohello", "BaseLib.dll"))
	if a == "" || b == "" || a == b {
		t.Fatalf("two builds: %q %q", a, b)
	}
	for _, text := range []string{"", "MZ", "MZ" + string(make([]byte, 200))} {
		p := filepath.Join(t.TempDir(), "x.dll")
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if id, err := MVID(p); id != "" || !NoMVID(err) {
			t.Fatalf("%d bytes: %q %v", len(text), id, err)
		}
	}
	if _, err := MVID(filepath.Join(bin, "missing.dll")); err == nil || NoMVID(err) {
		t.Fatalf("missing file: %v", err)
	}
}
