//go:build windows || cgo

package gui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// TestRule11PWhoAddsSubscriptions: 11 §2.2: Can it run's subscribe actions add the Mods to
// the current list once installed (addTo "current"); the add a subscription page's Workshop
// subscribe adds nothing (no addTo).
func TestRule11PWhoAddsSubscriptions(t *testing.T) {
	read := func(name string) string {
		b, err := fs.ReadFile(assets, "assets/js/"+name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	screens := read("screens.js")
	i := strings.Index(screens, `case "subscribe":`)
	if i < 0 {
		t.Fatal(`screens.js has no "subscribe" action`)
	}
	block := screens[i:]
	if j := strings.Index(block[1:], "\n    case "); j > 0 {
		block = block[:j+1]
	}
	if !regexp.MustCompile(`api\.Subscribe\(\{[^}]*addTo: "current"`).MatchString(block) {
		t.Errorf("Can it run's subscribe action does not add to the current list:\n%s", block)
	}
	sub := read("subscribe.js")
	if strings.Contains(sub, "addTo") {
		t.Error("the add a subscription page adds its Mods to a list")
	}
	if !strings.Contains(sub, `{ kind: "workshop", url: text, steamcmd }`) {
		t.Error("the add a subscription page's Workshop request changed; recheck that it adds nothing")
	}
}
