package app_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestPackJSONWithBOM (V1 1.1.10 bug 2, 10 §1): a pack.json and state.json saved by Windows
// PowerShell 5 (Set-Content -Encoding UTF8 writes a BOM; Out-File writes UTF-16) still read:
// pack list, launch and import accept them.
func TestPackJSONWithBOM(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("enable", "pkg:tester.versions")
	e.MustRun("save")
	e.MustRun("pack", "build", "first")
	dir := filepath.Join(e.App.PacksDir(), "first")
	manifest := filepath.Join(dir, "pack.json")
	plain, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(manifest, "\xef\xbb\xbf"+string(plain))
	e.WriteFile(filepath.Join(dir, "state.json"), "\xef\xbb\xbf"+`{"last_played":"2026-12-01T10:00:00Z"}`)
	if out := e.MustRun("pack", "list"); !strings.Contains(out, "first") {
		t.Fatalf("pack list skips a pack whose pack.json has a BOM:\n%s", out)
	}
	if out, code := e.Run("pack", "launch", "first", "--dry-run"); code != 0 || !strings.Contains(out, "+ !ArchoPack_first_") {
		t.Fatalf("pack launch with a BOM: exit %d\n%s", code, out)
	}
	if ps, err := e.App.Packs(); err != nil || len(ps) != 1 || ps[0].LastPlayed.IsZero() {
		t.Fatalf("state.json with a BOM: %+v %v", ps, err)
	}

	// UTF-16 with a BOM (Out-File in Windows PowerShell 5).
	u := utf16.Encode([]rune(string(plain)))
	b := []byte{0xFF, 0xFE}
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	if err := os.WriteFile(manifest, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, code := e.Run("pack", "launch", "first", "--dry-run"); code != 0 {
		t.Fatalf("pack launch with UTF-16: exit %d\n%s", code, out)
	}

	// An exported list file with a BOM imports.
	list := filepath.Join(e.Root, "first.archolist.json")
	e.WriteFile(list, "\xef\xbb\xbf"+string(plain))
	if _, err := e.App.ImportPackWith(list, app.PackImport{}); err != nil && strings.Contains(err.Error(), "neither a pack") {
		t.Fatalf("a list file with a BOM is not recognised: %v", err)
	}
}

// TestConfigTOMLWithBOM: config.toml saved with a BOM keeps its first key (17 §3).
func TestConfigTOMLWithBOM(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte("\xef\xbb\xbftombstone_days = 7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := app.LoadConfig(p)
	if err != nil || c.TombstoneDays != 7 {
		t.Fatalf("config with a BOM: %+v %v", c, err)
	}
}
