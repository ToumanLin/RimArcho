package winres

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/icon"
)

// 16 §8.6: the .syso holds icon group 3 (the group Wails and Explorer read) with one PNG at
// each of 16, 20, 24, 32, 40, 48, 64 and 256 px, and version information whose FileVersion
// and ProductVersion are the release version, ProductName RimArcho and FileDescription the
// exe's own ("RimArcho command line" for archo.exe, "RimArcho" for RimArcho.exe, written by
// the release script before each build).
func TestRule168SysoIconsAndVersion(t *testing.T) {
	if IconGroupID != 3 {
		t.Fatalf("icon group %d, want 3", IconGroupID)
	}
	if want := []int{16, 20, 24, 32, 40, 48, 64, 256}; !slices.Equal(icon.Sizes, want) {
		t.Fatalf("icon sizes %v, want %v", icon.Sizes, want)
	}
	var icons []Icon
	for _, s := range icon.Sizes {
		icons = append(icons, Icon{Size: s, PNG: []byte("png")})
	}
	b, err := Syso(icons, Version{Version: "1.2.3", Description: "RimArcho command line", Filename: "archo.exe", Product: "RimArcho"})
	if err != nil {
		t.Fatal(err)
	}
	// GRPICONDIR: reserved 0, type 1 (icon), then the number of entries
	dir := make([]byte, 6)
	binary.LittleEndian.PutUint16(dir[2:], 1)
	binary.LittleEndian.PutUint16(dir[4:], uint16(len(icon.Sizes)))
	if !bytes.Contains(b, dir) {
		t.Errorf("no icon group of %d entries", len(icon.Sizes))
	}
	for _, kv := range [][2]string{{"FileVersion", "1.2.3"}, {"ProductVersion", "1.2.3"}, {"ProductName", "RimArcho"}, {"FileDescription", "RimArcho command line"}} {
		k, v := utf16z(kv[0]), utf16z(kv[1])
		at := bytes.Index(b, k)
		// the value follows its key, after at most 3 bytes of 32-bit alignment
		if at < 0 || !bytes.Contains(b[at+len(k):min(len(b), at+len(k)+len(v)+3)], v) {
			t.Errorf("version information lacks %s = %s", kv[0], kv[1])
		}
	}
	ps, err := os.ReadFile(filepath.Join("..", "..", "scripts", "release.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{`Write-Res $exe "RimArcho command line"`, `Write-Res "RimArcho.exe" "RimArcho"`} {
		if !strings.Contains(string(ps), line) {
			t.Errorf("release.ps1 does not run %s", line)
		}
	}
}
