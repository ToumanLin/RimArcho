package icon

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestRule168PearlIcon: with Archo off the window's icon is the player's Pearl design, a dark
// bow on a pearl tile, drawn from pearl.svg at every icon size: transparent outside the tile,
// a light tile, the dark bow at its centre (16 §8.6).
func TestRule168PearlIcon(t *testing.T) {
	for _, s := range append([]int{256}, Sizes...) {
		img, err := png.Decode(bytes.NewReader(PearlPNG(s)))
		if err != nil || img.Bounds().Dx() != s {
			t.Fatalf("size %d: %v", s, err)
		}
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Fatalf("size %d: corner not transparent", s)
		}
		// the tile's light face near its top edge, the bow's dark silk left of the knot
		r, g, b, a := img.At(s/2, s/8).RGBA()
		if a != 0xffff || r>>8 < 200 || g>>8 < 200 || b>>8 < 200 {
			t.Fatalf("size %d: tile not light at the top: %d %d %d %d", s, r>>8, g>>8, b>>8, a>>8)
		}
		r, g, b, _ = img.At(s*90/256, s*125/256).RGBA()
		if r>>8 > 110 || g>>8 > 110 || b>>8 > 110 {
			t.Fatalf("size %d: no dark bow left of centre: %d %d %d", s, r>>8, g>>8, b>>8)
		}
	}
	if len(pearl().ops) < 20 {
		t.Fatalf("pearl parsed into %d shapes", len(pearl().ops))
	}
	if string(Of(false, 32)) != string(PearlPNG(32)) || string(Of(true, 32)) != string(PNG(32)) {
		t.Fatal("Of does not pick the icon by Archo's switch")
	}
	if dir := os.Getenv("ICON_PREVIEW"); dir != "" {
		for _, s := range append([]int{256}, Sizes...) {
			os.WriteFile(filepath.Join(dir, "pearl"+strconv.Itoa(s)+".png"), PearlPNG(s), 0o644)
		}
	}
}
