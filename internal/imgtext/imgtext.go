// Package imgtext reads the text in a picture on this computer: PP-OCRv6 small (a text
// detector and a recogniser) through ONNX Runtime, called without cgo. It knows nothing of
// Mods or downloads: the caller names the folder that holds the three files (Files).
//
// Models: PaddlePaddle/PP-OCRv6_small_det_onnx and PP-OCRv6_small_rec_onnx (Apache-2.0);
// dict.txt.gz is the recogniser's character list from the latter's inference.yml.
package imgtext

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"path/filepath"
	"sort"
	"strings"
)

// Version names what decides a result: the models and the steps around them. A change
// makes stored results stale.
const Version = "ppocr6s-2"

// Limits of one picture.
const (
	MaxSide   = 40000 // longest side the reader accepts
	MaxPixels = 40e6
	// Lines are found on the picture at most findW wide, in pieces at most tileH high (and
	// findArea large), so memory stays bounded; the letters are read from the full picture.
	findW    = 1200
	findArea = 1.6e6
	tileH    = 1600
	tileLap  = 200
	maxLines = 2000
)

// Line is one line of text and its box in the picture's pixels.
type Line struct {
	X    int     `json:"x"`
	Y    int     `json:"y"`
	W    int     `json:"w"`
	H    int     `json:"h"`
	Text string  `json:"t"`
	Sure float64 `json:"s"` // mean confidence of its characters, 0 to 1
	// Par numbers the paragraph the line belongs to; lines come in reading order.
	Par int `json:"p"`
	ink [3]float64
}

// Result is the text of one picture.
type Result struct {
	W     int    `json:"w"`
	H     int    `json:"h"`
	Lines []Line `json:"lines"`
	// Unread counts the places that look like a line of text but could not be read: another
	// script, or ornament.
	Unread int `json:"unread,omitempty"`
	// Scaled: this was read from a smaller copy, for want of the original.
	Scaled bool `json:"scaled,omitempty"`
}

// Text is the picture's text: one line per paragraph.
func (r *Result) Text() string {
	var b strings.Builder
	for i, l := range r.Lines {
		if i > 0 {
			if l.Par != r.Lines[i-1].Par {
				b.WriteByte('\n')
			} else {
				b.WriteString(Joint(r.Lines[i-1].Text, l.Text))
			}
		}
		b.WriteString(l.Text)
	}
	return b.String()
}

// Joint is what goes between two lines of one paragraph: nothing between Chinese or
// Japanese characters, else a space.
func Joint(a, b string) string {
	x, y := []rune(a), []rune(b)
	if len(x) > 0 && len(y) > 0 && wide(x[len(x)-1]) && wide(y[0]) {
		return ""
	}
	return " "
}

func wide(r rune) bool {
	return r >= 0x3000 && r <= 0x30ff || r >= 0x3400 && r <= 0x9fff || r >= 0xff00 && r <= 0xffef
}

//go:embed dict.txt.gz
var dictGz []byte

func dictionary() ([]string, error) {
	z, err := gzip.NewReader(bytes.NewReader(dictGz))
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(z)
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n"), nil
}

// net runs one model: a 1×3×h×w picture in, the output and its shape out.
type net interface {
	run(data []float32, h, w int) ([]float32, []int64, error)
}

// Reader holds the loaded models. It is used by one goroutine.
type Reader struct {
	det, rec net
	dict     []string
	close    func()
}

// Open loads the runtime and the two models from dir, using at most threads threads.
func Open(dir string, threads int) (*Reader, error) {
	dict, err := dictionary()
	if err != nil {
		return nil, err
	}
	rt, err := openRuntime(filepath.Join(dir, RuntimeFile), max(1, threads))
	if err != nil {
		return nil, err
	}
	r := &Reader{dict: dict, close: rt.close}
	if r.det, err = rt.model(filepath.Join(dir, DetFile)); err == nil {
		r.rec, err = rt.model(filepath.Join(dir, RecFile))
	}
	if err != nil {
		rt.close()
		return nil, err
	}
	return r, nil
}

// Close frees the models. The runtime library stays loaded until the process ends.
func (r *Reader) Close() {
	if r.close != nil {
		r.close()
	}
}

// Files of the component's folder.
const (
	DetFile = "det.onnx"
	RecFile = "rec.onnx"
)

var errSize = errors.New("picture size out of range")

// Read returns the text of src.
func (r *Reader) Read(src image.Image) (*Result, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 1 || h < 1 || w > MaxSide || h > MaxSide || w > int(MaxPixels)/h {
		return nil, errSize
	}
	out := &Result{W: w, H: h}
	for _, t := range tiles(w, h) {
		part := flatten(src, image.Rect(b.Min.X, b.Min.Y+t.y0, b.Max.X, b.Min.Y+t.y1))
		lines, unread, err := r.readPart(part)
		if err != nil {
			return nil, err
		}
		out.Unread += unread
		for _, l := range lines {
			l.Y += t.y0
			// a line in the overlap belongs to the piece that holds its middle
			if mid := l.Y + l.H/2; mid < t.from || mid >= t.to {
				continue
			}
			out.Lines = append(out.Lines, l)
		}
		if len(out.Lines) > maxLines {
			return nil, fmt.Errorf("more than %d lines of text", maxLines)
		}
	}
	out.Lines = paragraphs(out.Lines, w)
	return out, nil
}

// shrink is how many times smaller a picture w wide is made to find its lines.
func shrink(w int) float64 { return max(1, float64(w)/findW) }

// tile reads rows y0 to y1 and keeps the lines whose middle is in from to to.
type tile struct{ y0, y1, from, to int }

func tiles(w, h int) []tile {
	k := shrink(w)
	high, lap := int(k*min(tileH, findArea*k/float64(w))), int(k*tileLap)
	if h <= high+lap {
		return []tile{{0, h, 0, h}}
	}
	var out []tile
	for y := 0; ; y += high - lap {
		t := tile{y0: y, y1: y + high, from: y + lap/2, to: y + high - lap/2}
		if y == 0 {
			t.from = 0
		}
		if t.y1+lap >= h {
			t.y1, t.to = h, h
			return append(out, t)
		}
		out = append(out, t)
	}
}

// readPart finds the lines of one piece and reads each; unread counts those it cannot read.
func (r *Reader) readPart(im *image.RGBA) (out []Line, unread int, err error) {
	// lines are found on a small copy: a larger one costs memory and finds no more
	small := im
	zoom := shrink(im.Rect.Dx())
	if zoom > 1 {
		small = shrunk(im, int(float64(im.Rect.Dx())/zoom), max(1, int(float64(im.Rect.Dy())/zoom)))
	}
	w, h := small.Rect.Dx(), small.Rect.Dy()
	// a border, and more above and below a very flat picture: the detector misses text
	// that touches the edge
	pad, padY := 12, 12
	if w > 8*h {
		padY += (w/8 - h) / 2
	}
	pw, ph := w+2*pad, h+2*padY
	k := math.Max(1, 736/float64(min(pw, ph)))
	if m := float64(max(pw, ph)); m*k > 1600 {
		k = math.Max(1, 1600/m)
	}
	r32 := func(v float64) int { return max(32, int(math.Round(v/32))*32) }
	W, H := r32(float64(pw)*k), r32(float64(ph)*k)
	framed := image.NewRGBA(image.Rect(0, 0, pw, ph))
	for i := 3; i < len(framed.Pix); i += 4 {
		framed.Pix[i] = 255
	}
	for y := 0; y < h; y++ {
		copy(framed.Pix[framed.PixOffset(pad, padY+y):][:4*w], small.Pix[y*small.Stride:][:4*w])
	}
	prob, shape, err := r.det.run(tensor(framed, framed.Rect, W, H, W, detNorm), H, W)
	if err != nil {
		return nil, 0, err
	}
	if len(shape) != 4 || len(prob) < W*H {
		return nil, 0, fmt.Errorf("unexpected detector output %v", shape)
	}
	for _, b := range boxes(prob, W, H, float64(pw)/float64(W), float64(ph)/float64(H), framed.Rect) {
		// the letters are read from the picture itself; one not made smaller keeps its
		// border, which helps with text at the edge
		page, at := framed, b
		b = b.Sub(image.Pt(pad, padY))
		if zoom > 1 {
			b = image.Rect(int(float64(b.Min.X)*zoom), int(float64(b.Min.Y)*zoom), int(math.Ceil(float64(b.Max.X)*zoom)), int(math.Ceil(float64(b.Max.Y)*zoom)))
			at = b.Intersect(im.Rect)
			page = im
		}
		if b = b.Intersect(im.Rect); b.Empty() {
			continue
		}
		text, sure, err := r.readLine(page, at)
		if err != nil {
			return nil, 0, err
		}
		// A lone uncertain character is a smudge in the artwork far more often than text.
		if text == "" || sure < .5 || len([]rune(text)) == 1 && sure < .8 {
			if b.Dx() > 3*b.Dy() {
				unread++
			}
			continue
		}
		out = append(out, Line{X: b.Min.X, Y: b.Min.Y, W: b.Dx(), H: b.Dy(), Text: text, Sure: math.Round(sure*1000) / 1000, ink: ink(im, b)})
	}
	return out, unread, nil
}

// boxes turns the detector's probability map into upright boxes in the picture's pixels,
// top to bottom and left to right.
func boxes(prob []float32, W, H int, fx, fy float64, limit image.Rectangle) []image.Rectangle {
	const on = .3
	seen := make([]bool, W*H)
	var out []image.Rectangle
	var q []int
	for i := range seen {
		if prob[i] <= on || seen[i] {
			continue
		}
		q = append(q[:0], i)
		seen[i] = true
		x0, y0, x1, y1, sum, n := W, H, 0, 0, 0., 0.
		for len(q) > 0 {
			j := q[len(q)-1]
			q = q[:len(q)-1]
			x, y := j%W, j/W
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			sum += float64(prob[j])
			n++
			for yy := max(0, y-1); yy <= min(H-1, y+1); yy++ {
				for xx := max(0, x-1); xx <= min(W-1, x+1); xx++ {
					if k := yy*W + xx; !seen[k] && prob[k] > on {
						seen[k] = true
						q = append(q, k)
					}
				}
			}
		}
		bw, bh := float64(x1-x0), float64(y1-y0)
		if n < 12 || sum/n < .5 || bh < 3 {
			continue
		}
		g := bw * bh * 1.6 / (2 * (bw + bh)) // the detector marks a text's core; grow it back
		out = append(out, image.Rect(int((float64(x0)-g)*fx), int((float64(y0)-g)*fy),
			int(math.Ceil((float64(x1)+g)*fx)), int(math.Ceil((float64(y1)+g)*fy))).Intersect(limit))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Min.Y != out[j].Min.Y {
			return out[i].Min.Y < out[j].Min.Y
		}
		return out[i].Min.X < out[j].Min.X
	})
	return out
}

// maxLineW bounds one line's width at the recogniser's height of 48 pixels.
const maxLineW = 3200

func (r *Reader) readLine(im *image.RGBA, b image.Rectangle) (string, float64, error) {
	if b.Dx() < 2 || b.Dy() < 2 {
		return "", 0, nil
	}
	w := min(maxLineW, max(16, int(math.Ceil(48*float64(b.Dx())/float64(b.Dy())))))
	W := max(320, (w+7)/8*8)
	p, shape, err := r.rec.run(tensor(im, b, w, 48, W, recNorm), 48, W)
	if err != nil {
		return "", 0, err
	}
	if len(shape) != 3 || int64(len(p)) < shape[1]*shape[2] {
		return "", 0, fmt.Errorf("unexpected recogniser output %v", shape)
	}
	text, sure := decode(p, int(shape[1]), int(shape[2]), r.dict)
	return text, sure, nil
}

// decode is the greedy CTC reading: the best class of each step, repeats and blanks (class
// 0) dropped; the class after the dictionary is a space.
func decode(p []float32, steps, classes int, dict []string) (string, float64) {
	var t strings.Builder
	last, sum, n := 0, 0., 0.
	for s := 0; s < steps; s++ {
		best, top := 0, float32(-1)
		for c, v := range p[s*classes : (s+1)*classes] {
			if v > top {
				best, top = c, v
			}
		}
		if best != 0 && best != last {
			if best-1 < len(dict) {
				t.WriteString(dict[best-1])
			} else {
				t.WriteByte(' ')
			}
			sum += float64(top)
			n++
		}
		last = best
	}
	if n == 0 {
		return "", 0
	}
	return strings.Join(strings.Fields(t.String()), " "), sum / n
}
