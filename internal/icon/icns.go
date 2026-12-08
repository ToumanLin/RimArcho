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
func MacImage(size int) *image.NRGBA {
	body := int(float64(size)*macBody + 0.5)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	off := (size - body) / 2
	draw.Draw(img, image.Rect(off, off, off+body, off+body), Image(body), image.Point{}, draw.Src)
	return img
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
