package imgtext

import (
	"image"
	"image/draw"
	"math"
	"sort"
)

// flatten copies r of src onto an opaque ground: Steam's dark page colour, for which authors
// draw, or white when a see-through picture holds nothing light (dark text only).
func flatten(src image.Image, r image.Rectangle) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(im, im.Rect, src, r.Min, draw.Src)
	clear, light, solid := false, 0, 0
	for i := 0; i < len(im.Pix); i += 4 {
		p := im.Pix[i : i+4]
		clear = clear || p[3] < 255
		if p[3] >= 128 {
			solid++
			if 299*int(p[0])+587*int(p[1])+114*int(p[2]) > 120*1000 {
				light++
			}
		}
	}
	if !clear {
		return im
	}
	ground := [3]uint32{27, 40, 56}
	if solid > 0 && light*200 < solid {
		ground = [3]uint32{255, 255, 255}
	}
	for i := 0; i < len(im.Pix); i += 4 {
		p := im.Pix[i : i+4]
		a := 255 - uint32(p[3])
		for c := range ground {
			p[c] += uint8(ground[c] * a / 255)
		}
		p[3] = 255
	}
	return im
}

type norm struct{ mean, std [3]float32 } // in BGR order, of values 0 to 1

var (
	detNorm = norm{[3]float32{.5, .5, .5}, [3]float32{.5, .5, .5}}
	recNorm = norm{[3]float32{.5, .5, .5}, [3]float32{.5, .5, .5}}
)

// tensor scales box of im to w×h and lays it out as planes B, G, R, zero to the right of w
// up to W.
func tensor(im *image.RGBA, box image.Rectangle, w, h, W int, n norm) []float32 {
	out := make([]float32, 3*h*W)
	cols, rows := weights(box.Dx(), w), weights(box.Dy(), h)
	// across first, one source row at a time, each added to the target rows it touches
	line := make([]float32, 3*w)
	next := 0 // the first target row not finished yet
	for y := 0; y < box.Dy(); y++ {
		src := im.Pix[im.PixOffset(box.Min.X, box.Min.Y+y):]
		for x, k := range cols {
			var b, g, r float32
			for i, v := range k.v {
				p := src[4*(k.at+i):]
				r, g, b = r+v*float32(p[0]), g+v*float32(p[1]), b+v*float32(p[2])
			}
			line[3*x], line[3*x+1], line[3*x+2] = b, g, r
		}
		for next < h && rows[next].at+len(rows[next].v) <= y {
			next++
		}
		for t := next; t < h && rows[t].at <= y; t++ {
			i := y - rows[t].at
			if i >= len(rows[t].v) {
				continue
			}
			v := rows[t].v[i] / 255
			for c := 0; c < 3; c++ {
				row := out[c*h*W+t*W:][:w]
				for x := range row {
					row[x] += v * line[3*x+c]
				}
			}
		}
	}
	for c := 0; c < 3; c++ {
		for y := 0; y < h; y++ {
			row := out[c*h*W+y*W:][:w]
			for x := range row {
				row[x] = (row[x] - n.mean[c]) / n.std[c]
			}
		}
	}
	return out
}

// shrunk is an opaque im at the size w×h.
func shrunk(im *image.RGBA, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	cols := weights(im.Rect.Dx(), w)
	row := make([]float32, 3*w)
	for y, k := range weights(im.Rect.Dy(), h) {
		clear(row)
		for j, v := range k.v {
			src := im.Pix[(k.at+j)*im.Stride:]
			for x, c := range cols {
				var r, g, b float32
				for i, u := range c.v {
					p := src[4*(c.at+i):]
					r, g, b = r+u*float32(p[0]), g+u*float32(p[1]), b+u*float32(p[2])
				}
				row[3*x] += v * r
				row[3*x+1] += v * g
				row[3*x+2] += v * b
			}
		}
		for x := range w {
			p := out.Pix[y*out.Stride+4*x:]
			p[0], p[1], p[2], p[3] = uint8(row[3*x]+.5), uint8(row[3*x+1]+.5), uint8(row[3*x+2]+.5), 255
		}
	}
	return out
}

type weight struct {
	at int
	v  []float32
}

// weights are a bilinear scale's factors from n pixels to m: two neighbours when it grows,
// a triangle as wide as the shrink when it shrinks.
func weights(n, m int) []weight {
	out := make([]weight, m)
	step := float64(n) / float64(m)
	half := math.Max(1, step)
	for i := range out {
		mid := (float64(i) + .5) * step
		from, to := max(0, int(math.Floor(mid-half))), min(n, int(math.Ceil(mid+half)))
		w := weight{at: from}
		sum := float32(0)
		for j := from; j < to; j++ {
			v := float32(math.Max(0, 1-math.Abs(float64(j)+.5-mid)/half))
			w.v = append(w.v, v)
			sum += v
		}
		for j := range w.v {
			w.v[j] /= sum
		}
		out[i] = w
	}
	return out
}

// ink is the text's colour in b: the mean of the pixels farthest from the commonest colour.
func ink(im *image.RGBA, b image.Rectangle) [3]float64 {
	count := map[[3]uint8]int{}
	each := func(f func(p []uint8)) {
		step := max(1, b.Dy()/64) // large letters need no more samples than small ones
		for y := b.Min.Y; y < b.Max.Y; y += step {
			for x := b.Min.X; x < b.Max.X; x += step {
				f(im.Pix[im.PixOffset(x, y):])
			}
		}
	}
	var ground [3]uint8
	each(func(p []uint8) {
		k := [3]uint8{p[0] / 12, p[1] / 12, p[2] / 12}
		if count[k]++; count[k] > count[ground] {
			ground = k
		}
	})
	dist := func(p []uint8) float64 {
		d := 0.
		for c := range ground {
			d += math.Abs(float64(p[c]) - 12*float64(ground[c]) - 6)
		}
		return d
	}
	var ds []float64
	each(func(p []uint8) { ds = append(ds, dist(p)) })
	sort.Float64s(ds)
	far := ds[len(ds)*93/100]
	var sum [3]float64
	n := 0.
	each(func(p []uint8) {
		if dist(p) >= far {
			for c := range sum {
				sum[c] += float64(p[c])
			}
			n++
		}
	})
	for c := range sum {
		sum[c] /= n
	}
	return sum
}
