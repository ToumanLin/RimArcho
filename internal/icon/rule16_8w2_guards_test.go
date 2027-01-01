package icon

import (
	"image/color"
	"math"
	"testing"
)

// 16 §8.6: the icon is the chibi Archo's head and the hand at her chin, which comes
// in from the bottom edge, no shoulders or body, on a rounded #A5B4FC tile (radius 0.22 of the side); below 48 px it is the
// closer picture with the larger question mark.
func TestRule168IconCrop(t *testing.T) {
	if Base != (color.NRGBA{0xA5, 0xB4, 0xFC, 0xFF}) || cornerR != 0.22 || smallBelow != 48 {
		t.Fatalf("base %v radius %v small below %d", Base, cornerR, smallBelow)
	}
	for _, n := range []int{256, 40} {
		img := Image(n)
		tile := func(x, y int) bool {
			c := img.NRGBAAt(x, y)
			off := func(a, b uint8) float64 { return math.Abs(float64(a) - float64(b)) }
			return c.A == 0 || max(off(c.R, Base.R), off(c.G, Base.G), off(c.B, Base.B)) < 24
		}
		// The head across its widest part, under the question mark, and
		// what of it meets the bottom edge: the hand comes in from there, a body would fill it.
		lo, hi, edge := n, -1, 0
		for y := n * 45 / 100; y < n; y++ {
			for x := range n {
				if !tile(x, y) {
					lo, hi = min(lo, x), max(hi, x)
					if y == n-1 {
						edge++
					}
				}
			}
		}
		if mid := float64(lo+hi+1) / 2 / float64(n); mid < 0.46 || mid > 0.54 {
			t.Errorf("%d px: the head's middle is at %.2f of the width (%d-%d)", n, mid, lo, hi)
		}
		if edge < n/20 || edge > n*45/100 {
			t.Errorf("%d px: %d pixels of the bottom edge are not the tile; the hand floats or a body shows", n, edge)
		}
	}
	if SVG(16) != SVG(40) || SVG(48) != SVG(256) || SVG(40) == SVG(48) {
		t.Error("the favicon SVG does not follow the two pictures")
	}
}
