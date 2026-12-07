package icon

import (
	"image/color"
	"strings"
	"testing"
)

// 16 §8.6: the icon is the portrait on a rounded #1B1D23 square (radius 0.22 of the side);
// from 48 px it shows the whole 1024 viewBox, at 40 px and below only the head
// (viewBox x 120–910, y 170–960).
func TestRule168IconCrop(t *testing.T) {
	if Base != (color.NRGBA{0x1B, 0x1D, 0x23, 0xFF}) || cornerR != 0.22 {
		t.Fatalf("base %v radius %v", Base, cornerR)
	}
	for _, s := range Sizes {
		x, y, w := crop(s)
		want := [3]float64{0, 0, 1024}
		if s <= 40 {
			want = [3]float64{120, 170, 790}
		}
		if [3]float64{x, y, w} != want {
			t.Errorf("%d px shows %v %v %v, want %v", s, x, y, w, want)
		}
	}
	if !strings.Contains(SVG(48), `viewBox="0 0 1024 1024"`) || !strings.Contains(SVG(40), `viewBox="120 170 790 790"`) {
		t.Error("the favicon SVG does not follow the crop")
	}
}
