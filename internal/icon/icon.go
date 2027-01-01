// Package icon draws RimArcho's icon (16 §8.6): the chibi Archo thinking, only her head
// and the hand at her chin, with a large question mark
// and her outline in violet behind her, on a rounded black tile. It renders PNGs at any size
// for the window and the Windows resources, and the same picture as SVG for the page.
package icon

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sync"
)

// The artwork is two square pictures on the tile's colour, with a thin white rim and a
// violet (#4F46E5) silhouette 6% up and to the left (the user's choice, 2026-12-31;
// it replaced docs/assets/portrait.svg): archo.png (1024 px) from 48 px, and below that
// archo-small.png (320 px), drawn closer and with a larger question mark so both stay
// readable. They are crayon drawings, so they are pictures and not vectors.
//
//go:embed archo.png
var archoPNG []byte

//go:embed archo-small.png
var archoSmallPNG []byte

// Base is the tile's colour behind Archo (16 §8.6).
var Base = color.NRGBA{0, 0, 0, 0xFF}

// Sizes are the icon sizes of the Windows icon group (16 §8.6).
var Sizes = []int{16, 20, 24, 32, 40, 48, 64, 256}

const cornerR = 0.22 // rounded tile, as a fraction of the size

const smallBelow = 48 // sizes under this show archo-small.png

var (
	art      = sync.OnceValue(func() *image.NRGBA { return decode(archoPNG) })
	artSmall = sync.OnceValue(func() *image.NRGBA { return decode(archoSmallPNG) })
)

func decode(b []byte) *image.NRGBA {
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		panic(err) // the embedded file is checked by the tests
	}
	img := image.NewNRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	return img
}

// picture is what a size shows: size×size RGB samples in 0..255.
func picture(size int) []float64 {
	if size < smallBelow {
		p := resize(artSmall(), size)
		sharpen(p, size)
		return p
	}
	return resize(art(), size)
}

// resize scales an opaque square picture to size×size with a Lanczos filter.
func resize(src *image.NRGBA, size int) []float64 {
	n := src.Bounds().Dx()
	scale := float64(n) / float64(size)
	width := math.Max(scale, 1)
	sinc := func(x float64) float64 {
		if x == 0 {
			return 1
		}
		return math.Sin(math.Pi*x) / (math.Pi * x)
	}
	type span struct {
		from int
		w    []float64
	}
	spans := make([]span, size)
	for i := range spans {
		c := (float64(i)+0.5)*scale - 0.5
		from, to := max(int(math.Ceil(c-3*width)), 0), min(int(math.Floor(c+3*width)), n-1)
		w, sum := make([]float64, to-from+1), 0.0
		for j := range w {
			if x := (float64(from+j) - c) / width; math.Abs(x) < 3 {
				w[j] = sinc(x) * sinc(x/3)
			}
			sum += w[j]
		}
		for j := range w {
			w[j] /= sum
		}
		spans[i] = span{from, w}
	}
	rows := make([]float64, n*size*3) // scaled across
	for y := range n {
		for x, s := range spans {
			for j, w := range s.w {
				p := src.Pix[src.PixOffset(s.from+j, y):]
				for c := range 3 {
					rows[(y*size+x)*3+c] += w * float64(p[c])
				}
			}
		}
	}
	out := make([]float64, size*size*3)
	for y, s := range spans {
		for j, w := range s.w {
			for k, v := range rows[(s.from+j)*size*3 : (s.from+j+1)*size*3] {
				out[y*size*3+k] += w * v
			}
		}
	}
	return out
}

// sharpen adds back some of what the small sizes lose: each sample moves away from the
// average of its neighbourhood.
func sharpen(p []float64, size int) {
	src := append([]float64(nil), p...)
	for y := range size {
		for x := range size {
			for c := range 3 {
				var sum, n float64
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if u, v := x+dx, y+dy; u >= 0 && v >= 0 && u < size && v < size {
							sum += src[(v*size+u)*3+c]
							n++
						}
					}
				}
				i := (y*size+x)*3 + c
				p[i] += 0.3 * (src[i] - sum/n)
			}
		}
	}
}

func inRoundRect(x, y float64) bool {
	if x < 0 || y < 0 || x > 1 || y > 1 {
		return false
	}
	qx := math.Max(math.Abs(x-0.5)-(0.5-cornerR), 0)
	qy := math.Max(math.Abs(y-0.5)-(0.5-cornerR), 0)
	return qx*qx+qy*qy <= cornerR*cornerR
}

// roundRectCoverage is the share of a pixel inside the rounded base (4×4 samples).
func roundRectCoverage(px, py, size int) float64 {
	const ss = 4
	in := 0
	for sy := 0; sy < ss; sy++ {
		for sx := 0; sx < ss; sx++ {
			x := (float64(px) + (float64(sx)+0.5)/ss) / float64(size)
			y := (float64(py) + (float64(sy)+0.5)/ss) / float64(size)
			if inRoundRect(x, y) {
				in++
			}
		}
	}
	return float64(in) / ss / ss
}

// Image renders the icon at size×size, clipped to the rounded tile.
func Image(size int) *image.NRGBA {
	p := picture(size)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	b8 := func(v float64) uint8 { return uint8(math.Round(min(max(v, 0), 255))) }
	for y := range size {
		for x := range size {
			if cov := roundRectCoverage(x, y, size); cov > 0 {
				i := (y*size + x) * 3
				img.SetNRGBA(x, y, color.NRGBA{b8(p[i]), b8(p[i+1]), b8(p[i+2]), b8(cov * 255)})
			}
		}
	}
	return img
}

// PNG encodes the icon at a size.
func PNG(size int) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, Image(size)); err != nil {
		panic(err) // encoding an in-memory NRGBA cannot fail
	}
	return buf.Bytes()
}

// SVG is the icon as an SVG document holding the picture a size×size image shows: the small
// one below 48 px, else the 256 px icon.
func SVG(size int) string {
	n := 256
	if size < smallBelow {
		n = 40
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256">
<title>RimArcho</title>
<image width="256" height="256" href="data:image/png;base64,%s"/>
</svg>
`, base64.StdEncoding.EncodeToString(PNG(n)))
}
