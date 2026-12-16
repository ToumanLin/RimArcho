package icon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/png"
)

// macBody is the rounded square's side on Apple's 1024 px icon grid: macOS draws app
// icons with a margin around the body, so the Mac icon is the same icon, smaller, centred
// on a transparent canvas (16 §8.6).
const macBody = 824.0 / 1024

// MacImage renders the Mac icon at size×size.
func MacImage(size int) *image.NRGBA { return onMacGrid(size, Image) }

// onMacGrid draws an icon's body at Apple's size on a transparent size×size canvas.
func onMacGrid(size int, body func(int) *image.NRGBA) *image.NRGBA {
	n := int(float64(size)*macBody + 0.5)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	off := (size - n) / 2
	draw.Draw(img, image.Rect(off, off, off+n, off+n), body(n), image.Point{}, draw.Src)
	return img
}

// MacPNG and MacPearlPNG are the Dock's icon while RimArcho runs, with Archo or without her
// (ui.archo.motion off, 16 §8.6), on Apple's grid as in the icns.
func MacPNG(size int) []byte      { return encode(MacImage(size)) }
func MacPearlPNG(size int) []byte { return encode(onMacGrid(size, PearlImage)) }

func encode(img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err) // encoding an in-memory NRGBA cannot fail
	}
	return buf.Bytes()
}

// icnsTypes are the icon family's PNG entries: type and pixel size (16, 32, 64 for the
// 1x and 2x of 16 and 32 points, up to 1024 for 512 points at 2x).
var icnsTypes = []struct {
	typ  string
	size int
}{
	{"icp4", 16}, {"icp5", 32}, {"ic11", 32}, {"ic12", 64}, {"ic07", 128},
	{"ic13", 256}, {"ic08", 256}, {"ic14", 512}, {"ic09", 512}, {"ic10", 1024},
}

// ICNS is the application icon file of RimArcho.app (Contents/Resources/RimArcho.icns),
// written by scripts/macapp: an "icns" family of PNG images, each size rendered once.
func ICNS() []byte {
	rendered := map[int][]byte{}
	var body bytes.Buffer
	for _, e := range icnsTypes {
		b, ok := rendered[e.size]
		if !ok {
			var buf bytes.Buffer
			if err := png.Encode(&buf, MacImage(e.size)); err != nil {
				panic(err) // encoding an in-memory NRGBA cannot fail
			}
			b = buf.Bytes()
			rendered[e.size] = b
		}
		body.WriteString(e.typ)
		binary.Write(&body, binary.BigEndian, uint32(8+len(b)))
		body.Write(b)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	binary.Write(&out, binary.BigEndian, uint32(8+body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}
