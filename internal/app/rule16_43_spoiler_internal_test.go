package app

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/bbcode"
)

// 16 §4.3 items 6 and 8 (#72): a translated Workshop page keeps its spoilers and strikes, so
// the translated description covers what the default one covers: Steam's bb_spoiler and
// bb_strike spans become [spoiler] and [strike], nested ones included.
func TestRule16SpoilerSurvivesTheWorkshopPage(t *testing.T) {
	t.Parallel()
	page := `<div class="workshopItemDescription">a <span class="bb_strike">old</span> <span class="bb_spoiler"><span>secret <span class="bb_strike">x</span></span></span></div>`
	_, got, err := parseWorkshopPage(strings.NewReader(page))
	if want := "a [strike]old[/strike] [spoiler]secret [strike]x[/strike][/spoiler]"; err != nil || got != want {
		t.Fatalf("got %q %v, want %q", got, err, want)
	}
	for _, b := range bbcode.Parse(got) {
		for _, s := range b.Spans {
			hidden := s.Text == "secret " || s.Text == "x"
			if (s.Spoiler > 0) != hidden || s.Strike != (s.Text == "old" || s.Text == "x") {
				t.Errorf("span %+v", s)
			}
		}
	}
}
