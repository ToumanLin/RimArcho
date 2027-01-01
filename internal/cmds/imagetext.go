package cmds

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// image-text is the helper process that reads cached description images (16 §4.3); the
// text itself is asked for with `archo describe <ref> --images`.

func init() {
	register(&Command{Name: "image-text", Args: "<cached image>…", Summary: "helper: read the text of images in the cache", MinArgs: 0, MaxArgs: -1,
		Flags: []Flag{{Name: "check", Help: "only load the reader"}}, Hidden: true, Run: imageTextCmd})
}

func imageTextCmd(c *Ctx, a *Args) (*render.Doc, error) {
	err := c.App.ImageTextWorker(a.Pos, a.Bool("check"), func(l string) {
		if Progress != nil {
			Progress("progress: " + l)
		}
	})
	if err != nil {
		return nil, err
	}
	d, _ := render.New("read")
	return d, nil
}

// imageTexts adds the text in the description's images to doc.
func imageTexts(c *Ctx, doc *render.Doc, root *render.Node, urls []string) error {
	n := root.Section("Text in images")
	if len(urls) == 0 {
		n.Add("(no images)")
		return nil
	}
	i := 0
	err := c.App.ReadImageTexts(c.Context, urls, func(t app.ImageText) {
		i++
		s := n.Section(fmt.Sprintf("image %d", i))
		s.KV("url", t.URL)
		if t.Scaled {
			s.KV("read from", "the smaller cached copy; the original could not be loaded, run again to retry")
		}
		switch t.State {
		case app.ImageTextFound:
			for _, l := range strings.Split(t.Text(), "\n") {
				s.Add(l)
			}
		case app.ImageTextNone:
			s.Add("(no text)")
		case app.ImageTextUnclear:
			s.Add("(text not recognised; Korean and Russian are not supported)")
		case app.ImageTextNoImage:
			s.Add("(image not loaded)")
		default:
			s.Add("(reading failed)")
		}
	})
	if errors.Is(err, app.ErrNoImageText) {
		if !c.App.ImageTextAvailable() {
			n.Add("(the image text reader is not available for this system)")
			return nil
		}
		n.Add(fmt.Sprintf("(not read: the image text reader is not installed; %s to download)", render.Size(c.App.OfferImageText().Bytes)))
		doc.AddNext("archo deps install image-text")
		return nil
	}
	return err
}
