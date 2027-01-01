package imgtext

import (
	"math"
	"sort"
)

// paragraphs puts lines of one size and colour that stand right under each other together,
// numbers the paragraphs in reading order and returns the lines paragraph by paragraph.
func paragraphs(lines []Line, w int) []Line {
	row := int(rowStep * max(1, float64(w)/rowWidth))
	sort.SliceStable(lines, func(i, j int) bool {
		// lines side by side differ by a few pixels in height: the left one comes first
		if d := lines[i].Y - lines[j].Y; d != 0 {
			return d < 0
		}
		return lines[i].X < lines[j].X
	})
	type par struct {
		x0   int
		at   []int
		last Line
		gap  float64 // between its last two lines
	}
	var ps []*par
next:
	for i, l := range lines {
		h := float64(l.H)
		for k := len(ps) - 1; k >= 0; k-- {
			p := ps[k]
			a := p.last
			ratio, gap := h/float64(a.H), float64(l.Y-a.Y-a.H)
			left := math.Abs(float64(l.X-p.x0)) < .8*h
			mid := math.Abs(float64(2*l.X+l.W-2*a.X-a.W)/2) < h
			if ratio > .78 && ratio < 1.28 && gap > -.45*h && gap < .55*h && (len(p.at) == 1 || gap-p.gap < .3*h) && (left || mid) && near(l.ink, a.ink) {
				p.at, p.last, p.x0, p.gap = append(p.at, i), l, min(p.x0, l.X), gap
				continue next
			}
		}
		ps = append(ps, &par{x0: l.X, at: []int{i}, last: l})
	}
	// paragraphs that start on one line read from left to right
	sort.SliceStable(ps, func(i, j int) bool {
		a, b := lines[ps[i].at[0]], lines[ps[j].at[0]]
		return a.Y/row < b.Y/row || a.Y/row == b.Y/row && a.X < b.X
	})
	out := make([]Line, 0, len(lines))
	for n, p := range ps {
		for _, i := range p.at {
			l := lines[i]
			l.Par = n
			out = append(out, l)
		}
	}
	return out
}

// rowStep: paragraphs whose tops are in the same band of this many pixels are a row, in a
// picture up to rowWidth wide; the band grows with a wider one.
const rowStep, rowWidth = 12, 720

func near(a, b [3]float64) bool {
	return math.Abs(a[0]-b[0])+math.Abs(a[1]-b[1])+math.Abs(a[2]-b[2]) < 100
}
