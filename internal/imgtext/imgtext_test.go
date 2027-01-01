package imgtext

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The models are played by two small nets: the detector marks green pixels, the recogniser
// answers the word whose number is the line's blue.
type detNet struct {
	sizes []image.Point
	err   error
}

func (d *detNet) run(data []float32, h, w int) ([]float32, []int64, error) {
	d.sizes = append(d.sizes, image.Pt(w, h))
	out := make([]float32, w*h)
	for i := range out {
		if data[w*h+i] > 0 { // the green plane, −1 to 1
			out[i] = .9
		}
	}
	return out, []int64{1, 1, int64(h), int64(w)}, d.err
}

type recNet struct {
	words []string
	sure  float32
}

var letters = strings.Split("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", "")

func (r *recNet) run(data []float32, h, w int) ([]float32, []int64, error) {
	// the line's box is at the left and 48 high: its middle row, a little inside
	blue := (data[h/2*w+16] + 1) / 2 * 255
	word := r.words[int(math.Round(float64(blue)/20))%len(r.words)]
	classes := len(letters) + 2
	out := make([]float32, 2*len(word)*classes)
	for i, c := range word {
		k := classes - 1 // the space
		if at := strings.IndexRune(strings.Join(letters, ""), c); at >= 0 {
			k = at + 1
		}
		out[2*i*classes+k] = r.sure
		out[(2*i+1)*classes] = 1 // a blank between, so doubled letters stay
	}
	return out, []int64{1, int64(2 * len(word)), int64(classes)}, nil
}

// picture has a green bar for each line, its blue naming the word.
func picture(w, h int, bars ...image.Rectangle) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(im, im.Rect, image.Black, image.Point{}, draw.Src)
	for i, b := range bars {
		draw.Draw(im, b, image.NewUniform(color.RGBA{0, 255, uint8(20 * (i % 12)), 255}), image.Point{}, draw.Src)
	}
	return im
}

// A picture's lines come back where they stand, in the picture's own pixels, and joined
// into paragraphs.
func TestReadFindsLinesInPlace(t *testing.T) {
	r := &Reader{det: &detNet{}, rec: &recNet{words: []string{"Tomb maker", "raise tombs", "for the fallen"}, sure: .97}, dict: letters}
	bars := []image.Rectangle{image.Rect(40, 20, 300, 56), image.Rect(40, 90, 500, 110), image.Rect(40, 120, 480, 140)}
	got, err := r.Read(picture(720, 200, bars...))
	if err != nil {
		t.Fatal(err)
	}
	if got.W != 720 || got.H != 200 || got.Text() != "Tomb maker\nraise tombs for the fallen" {
		t.Fatalf("%dx%d %q", got.W, got.H, got.Text())
	}
	for i, l := range got.Lines {
		b := image.Rect(l.X, l.Y, l.X+l.W, l.Y+l.H)
		if !bars[i].In(b) || b.Dx() > bars[i].Dx()+60 || b.Dy() > bars[i].Dy()+60 || !b.In(image.Rect(0, 0, 720, 200)) {
			t.Errorf("line %d at %v, drawn at %v", i, b, bars[i])
		}
		if l.Sure != .97 {
			t.Errorf("line %d: confidence %v", i, l.Sure)
		}
	}
}

// A tall picture is read in pieces of bounded height; a line in an overlap is read once.
func TestReadTallPictureInPieces(t *testing.T) {
	var bars []image.Rectangle
	for y := 30; y < 4960; y += 70 {
		bars = append(bars, image.Rect(40, y, 400, y+24))
	}
	det := &detNet{}
	r := &Reader{det: det, rec: &recNet{words: []string{"line"}, sure: .9}, dict: letters}
	got, err := r.Read(picture(600, 5000, bars...))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lines) != len(bars) {
		t.Fatalf("%d lines of %d", len(got.Lines), len(bars))
	}
	if len(det.sizes) < 3 {
		t.Fatalf("read in %d pieces", len(det.sizes))
	}
	for _, s := range det.sizes {
		if s.X*s.Y > 2200*2200 {
			t.Errorf("a piece of %v", s)
		}
	}
	at := 0
	for _, x := range tiles(600, 5000) { // the pieces' own rows meet without a gap
		if x.from != at || x.y0 > x.from || x.y1 < x.to {
			t.Fatalf("piece %+v after %d", x, at)
		}
		at = x.to
	}
	if at != 5000 {
		t.Fatalf("pieces end at %d", at)
	}
}

// 16 §4.3: a picture far larger than the page is searched for lines on a small copy, so
// memory stays bounded, while the letters come from the full picture and the boxes are in
// its pixels: the same share of the picture as on a copy a quarter of the size.
func TestRule164ImageTextLargePicture(t *testing.T) {
	scale := func(b image.Rectangle, k int) image.Rectangle {
		return image.Rect(k*b.Min.X, k*b.Min.Y, k*b.Max.X, k*b.Max.Y)
	}
	bars := []image.Rectangle{image.Rect(60, 40, 500, 70), image.Rect(60, 400, 460, 424), image.Rect(60, 900, 600, 930)}
	read := func(k int) (*Result, *detNet) {
		det, rec := &detNet{}, &recNet{words: []string{"one", "two", "three"}, sure: .95}
		var big []image.Rectangle
		for _, b := range bars {
			big = append(big, scale(b, k))
		}
		got, err := (&Reader{det: det, rec: rec, dict: letters}).Read(picture(720*k, 1000*k, big...))
		if err != nil || len(got.Lines) != len(bars) {
			t.Fatalf("at %d: %+v %v", k, got, err)
		}
		return got, det
	}
	small, _ := read(1)
	large, det := read(4)
	if large.W != 2880 || large.H != 4000 || large.Text() != small.Text() {
		t.Fatalf("%dx%d %q, small %q", large.W, large.H, large.Text(), small.Text())
	}
	for _, s := range det.sizes {
		if s.X*s.Y > 2_200_000 {
			t.Errorf("searched at %v", s)
		}
	}
	for i, l := range large.Lines {
		b := image.Rect(l.X, l.Y, l.X+l.W, l.Y+l.H)
		if !scale(bars[i], 4).In(b) {
			t.Errorf("line %d at %v misses %v", i, b, scale(bars[i], 4))
		}
		for name, d := range map[string]int{"x": l.X/4 - small.Lines[i].X, "y": l.Y/4 - small.Lines[i].Y, "w": l.W/4 - small.Lines[i].W, "h": l.H/4 - small.Lines[i].H} {
			if d < -8 || d > 8 {
				t.Errorf("line %d: %s is %d px off on the page", i, name, d)
			}
		}
	}
}

// Text-like places that cannot be read are counted, not returned as letters.
func TestReadCountsWhatItCannotRead(t *testing.T) {
	r := &Reader{det: &detNet{}, rec: &recNet{words: []string{"garbage"}, sure: .3}, dict: letters}
	got, err := r.Read(picture(600, 200, image.Rect(40, 40, 400, 64), image.Rect(40, 110, 60, 130)))
	if err != nil || len(got.Lines) != 0 || got.Unread != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = r.Read(picture(600, 200))
	if err != nil || len(got.Lines) != 0 || got.Unread != 0 {
		t.Fatalf("an empty picture: %+v %v", got, err)
	}
}

func TestReadRefusesSizesAndPassesErrors(t *testing.T) {
	r := &Reader{det: &detNet{err: errors.New("no memory")}, rec: &recNet{}, dict: letters}
	if _, err := r.Read(image.NewRGBA(image.Rect(0, 0, 0, 10))); !errors.Is(err, errSize) {
		t.Error(err)
	}
	if _, err := r.Read(&image.Uniform{C: color.Black}); !errors.Is(err, errSize) {
		t.Error(err)
	}
	if _, err := r.Read(picture(100, 100)); err == nil || err.Error() != "no memory" {
		t.Error(err)
	}
}

func TestDecodeDropsRepeatsAndBlanks(t *testing.T) {
	dict := []string{"a", "b"}
	step := func(k int, v float32) []float32 { p := make([]float32, 4); p[k] = v; return p }
	var p []float32
	for _, s := range [][]float32{step(1, .9), step(1, .9), step(0, 1), step(1, .7), step(3, .8), step(2, .8)} {
		p = append(p, s...)
	}
	text, sure := decode(p, 6, 4, dict)
	if text != "aa b" || math.Abs(sure-.8) > 1e-6 {
		t.Fatalf("%q %v", text, sure)
	}
	if text, sure := decode(step(0, 1), 1, 4, dict); text != "" || sure != 0 {
		t.Fatalf("blank: %q %v", text, sure)
	}
}

// Lines are one paragraph when size, colour, gap and edge agree; a title, another colour, a
// larger gap and a second column start their own.
func TestParagraphs(t *testing.T) {
	white, gold := [3]float64{230, 230, 230}, [3]float64{240, 200, 90}
	l := func(text string, x, y, w, h int, ink [3]float64) Line {
		return Line{Text: text, X: x, Y: y, W: w, H: h, ink: ink}
	}
	got := (&Result{Lines: paragraphs([]Line{
		l("Title", 20, 10, 200, 36, white),
		l("first", 20, 56, 300, 20, white), l("second", 20, 82, 300, 20, white),
		l("warning", 20, 108, 300, 20, gold),
		l("later", 20, 150, 300, 20, white),
		l("right", 400, 58, 200, 20, white), l("column", 400, 84, 200, 20, white),
	}, 720)}).Text()
	if want := "Title\nfirst second\nright column\nwarning\nlater"; got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}

func TestJoint(t *testing.T) {
	han := string([]rune{0x6a21, 0x7ec4})
	for _, c := range []struct{ a, b, want string }{{"raise", "tombs", " "}, {han, han, ""}, {han, "Mod", " "}, {"", han, " "}} {
		if got := Joint(c.a, c.b); got != c.want {
			t.Errorf("%q + %q: %q", c.a, c.b, got)
		}
	}
}

// A scale keeps a flat colour and the sum of the light, both ways.
func TestWeights(t *testing.T) {
	for _, c := range [][2]int{{10, 32}, {320, 48}, {7, 7}, {1, 5}} {
		for i, w := range weights(c[0], c[1]) {
			sum := float32(0)
			for _, v := range w.v {
				sum += v
			}
			if math.Abs(float64(sum)-1) > 1e-5 || w.at < 0 || w.at+len(w.v) > c[0] {
				t.Fatalf("%v at %d: %+v", c, i, w)
			}
		}
	}
	im := picture(40, 20)
	draw.Draw(im, im.Rect, image.NewUniform(color.RGBA{255, 0, 51, 255}), image.Point{}, draw.Src)
	p := tensor(im, im.Rect, 16, 48, 24, recNorm)
	for c, want := range []float32{-.6, -1, 1} { // blue, green, red
		if got := p[c*48*24+24*24+8]; math.Abs(float64(got-want)) > 1e-4 {
			t.Errorf("plane %d: %v, want %v", c, got, want)
		}
		if got := p[c*48*24+24*24+20]; got != 0 {
			t.Errorf("plane %d beyond the line: %v", c, got)
		}
	}
}

// A transparent picture gets a ground its text stands out from.
func TestFlattenTransparent(t *testing.T) {
	for _, c := range []struct {
		text  uint8
		light bool
	}{{20, true}, {240, false}} {
		im := image.NewNRGBA(image.Rect(0, 0, 20, 20))
		draw.Draw(im, image.Rect(5, 5, 15, 15), image.NewUniform(color.NRGBA{c.text, c.text, c.text, 255}), image.Point{}, draw.Src)
		got := flatten(im, im.Rect)
		if p := got.RGBAAt(1, 1); p.A != 255 || (p.R > 128) != c.light {
			t.Errorf("text %d on %v", c.text, p)
		}
		if p := got.RGBAAt(10, 10); p.R != c.text {
			t.Errorf("text %d became %v", c.text, p)
		}
	}
}

// A dark picture that fades out keeps its light letters readable: only one with nothing light
// in it gets a white ground.
func TestFlattenDarkPictureWithLightText(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 200, 20))
	draw.Draw(im, image.Rect(0, 0, 150, 20), image.Black, image.Point{}, draw.Src)
	draw.Draw(im, image.Rect(150, 5, 160, 15), image.NewUniform(color.NRGBA{220, 220, 220, 255}), image.Point{}, draw.Src)
	if p := flatten(im, im.Rect).RGBAAt(190, 10); p.R > 60 {
		t.Errorf("light letters on %v", p)
	}
}

func TestShrunkKeepsColours(t *testing.T) {
	im := picture(400, 200, image.Rect(0, 0, 200, 200))
	got := shrunk(im, 100, 50)
	if got.Rect.Dx() != 100 || got.Rect.Dy() != 50 || got.RGBAAt(20, 25) != im.RGBAAt(80, 100) || got.RGBAAt(80, 25) != im.RGBAAt(320, 100) {
		t.Errorf("%v: %v %v", got.Rect, got.RGBAAt(20, 25), got.RGBAAt(80, 25))
	}
}

// Every download is pinned: a size, a SHA-256, https addresses, and for the models the
// publisher's commit. The dictionary is the recogniser's.
func TestFilesArePinned(t *testing.T) {
	sum := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for system := range runtimes {
		files := Files(system)
		if len(files) != 3 {
			t.Fatalf("%s: %d files", system, len(files))
		}
		for _, f := range files {
			if f.Size < 1 || !sum.MatchString(f.SHA256) || len(f.URLs) < 2 || f.Packed > f.Size {
				t.Errorf("%s %s: %+v", system, f.Name, f)
			}
			for _, u := range f.URLs {
				if !strings.HasPrefix(u, "https://") || strings.Contains(u, "/main/") || strings.Contains(u, "/master/") {
					t.Errorf("%s: %s", f.Name, u)
				}
			}
		}
	}
	if Files("plan9/386") != nil {
		t.Error("a reader for plan9")
	}
	d, err := dictionary()
	if err != nil || len(d) != 18708 {
		t.Fatalf("dictionary of %d: %v", len(d), err)
	}
}

func TestPresent(t *testing.T) {
	dir := t.TempDir()
	files := []File{{Name: "a", Size: 3}, {Name: "b", Size: 2}}
	os.WriteFile(filepath.Join(dir, "a"), []byte("123"), 0o600)
	if Present(dir, files) {
		t.Error("one file missing")
	}
	os.WriteFile(filepath.Join(dir, "b"), []byte("1"), 0o600)
	if Present(dir, files) {
		t.Error("one file short")
	}
	os.WriteFile(filepath.Join(dir, "b"), []byte("12"), 0o600)
	if !Present(dir, files) || Present(dir, nil) {
		t.Error("both files there; none asked for")
	}
}

// A folder without the runtime is an error, not a crash.
func TestOpenWithoutRuntime(t *testing.T) {
	if r, err := Open(t.TempDir(), 1); err == nil || r != nil {
		t.Fatalf("%v %v", r, err)
	}
}
