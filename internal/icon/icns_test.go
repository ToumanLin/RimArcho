package icon

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

// 16 §8.6: the Mac icon file is an icns family of PNGs at every size Finder and the Dock
// use, the same icon centred with Apple's margin (transparent corners, the base colour in
// the middle).
func TestICNS(t *testing.T) {
	b := ICNS()
	if string(b[:4]) != "icns" || int(binary.BigEndian.Uint32(b[4:8])) != len(b) {
		t.Fatal("bad header")
	}
	seen := map[string]int{}
	for p := 8; p < len(b); {
		typ, n := string(b[p:p+4]), int(binary.BigEndian.Uint32(b[p+4:p+8]))
		img, err := png.Decode(bytes.NewReader(b[p+8 : p+n]))
		if err != nil {
			t.Fatal(typ, err)
		}
		seen[typ] = img.Bounds().Dx()
		if img.Bounds().Dx() == 1024 {
			if _, _, _, a := img.At(40, 40).RGBA(); a != 0 {
				t.Error("no margin")
			}
			if r, g, bl, a := img.At(512, 900).RGBA(); a == 0 || r>>8 == 0xFF && g>>8 == 0xFF && bl>>8 == 0xFF {
				t.Error("no icon body", r, g, bl, a)
			}
		}
		p += n
	}
	for _, e := range icnsTypes {
		if seen[e.typ] != e.size {
			t.Errorf("%s: %d px, want %d", e.typ, seen[e.typ], e.size)
		}
	}
}
