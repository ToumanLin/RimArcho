package icon

import (
	_ "embed"
	"image"
	"sync"
)

// PearlArt is the icon without Archo (16 §8.6, ui.archo.motion off): a dark ribbon bow on a
// pearl tile, the player-supplied "Pearl" design (2026-12-15), a 256-unit SVG that draws its
// own rounded tile; outside it the image stays transparent.
//
//go:embed pearl.svg
var PearlArt []byte

var (
	pearlOnce sync.Once
	pearlArt  *artwork
)

func pearl() *artwork {
	pearlOnce.Do(func() {
		var err error
		if pearlArt, err = parseArtwork(PearlArt); err != nil {
			panic(err) // the embedded file is checked by the tests
		}
	})
	return pearlArt
}

// PearlImage renders the Pearl icon at size×size, the whole tile at every size.
func PearlImage(size int) *image.NRGBA { return pearl().render(size, 0, 0, 256, 256) }

// PearlPNG encodes the Pearl icon at a size.
func PearlPNG(size int) []byte { return encode(PearlImage(size)) }

// Of is the window's icon at a size: Archo's portrait, or Pearl when she is off.
func Of(archo bool, size int) []byte {
	if archo {
		return PNG(size)
	}
	return PearlPNG(size)
}
