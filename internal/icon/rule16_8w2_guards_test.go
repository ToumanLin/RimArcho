package icon

import (
	"image/color"
	"math"
	"testing"
)

// 16 §8.6: the icon is the chibi Archo's head and the hand at her chin, which comes
// in from the bottom edge, no shoulders or body, on a rounded black tile (radius 0.22 of the side)
// with her silhouette in #4F46E5 up and to the left; below 48 px it is the
// closer picture with the larger question mark.
func TestRule168IconCrop(t *testing.T) {
	if Base != (color.NRGBA{0, 0, 0, 0xFF}) || cornerR != 0.22 || smallBelow != 48 {
		t.Fatalf("base %v radius %v small below %d", Base, cornerR, smallBelow)
	}
	for _, n := range []int{256, 40} {
		img := Image(n)
		tile := func(x, y int) bool {
			c := img.NRGBAAt(x, y)
			off := func(a, b uint8) float64 { return math.Abs(float64(a) - float64(b)) }
			// the tile's black, the silhouette's violet, and the blends between the two
			k := min(float64(c.B)/0xE5, 1)
			return c.A == 0 || max(math.Abs(float64(c.R)-k*0x4F), math.Abs(float64(c.G)-k*0x46), off(c.B, uint8(k*0xE5))) < 24
		}
		violet := func(x, y int) bool { return tile(x, y) && img.NRGBAAt(x, y).B > 120 }
		left, right := 0, 0
		for y := range n {
			for x := range n {
				if violet(x, y) {
					if x < n/2 {
						left++
					} else {
						right++
					}
				}
			}
		}
		if left < n*n/100 || left < 2*right {
			t.Errorf("%d px: %d silhouette pixels on the left, %d on the right", n, left, right)
		}
		// The head across its widest part, under the question mark, and
		// the bright part of what meets the bottom edge (black clothes look like the tile):
		// the hand comes in from there, a body adds its shoulders.
		lo, hi, edge := n, -1, 0
		for y := n * 45 / 100; y < n; y++ {
			for x := range n {
				if !tile(x, y) {
					lo, hi = min(lo, x), max(hi, x)
					if c := img.NRGBAAt(x, y); y == n-1 && min(c.R, c.G, c.B) > 150 {
						edge++
					}
				}
			}
		}
		if mid := float64(lo+hi+1) / 2 / float64(n); mid < 0.46 || mid > 0.54 {
			t.Errorf("%d px: the head's middle is at %.2f of the width (%d-%d)", n, mid, lo, hi)
		}
		if edge < n/20 || edge > n*32/100 {
			t.Errorf("%d px: %d bright pixels on the bottom edge; the hand floats or a body shows", n, edge)
		}
	}
	if SVG(16) != SVG(40) || SVG(48) != SVG(256) || SVG(40) == SVG(48) {
		t.Error("the favicon SVG does not follow the two pictures")
	}
}
