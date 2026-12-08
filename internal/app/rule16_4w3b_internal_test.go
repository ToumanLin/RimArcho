package app

import "testing"

// 16 §4.3 item 4: the Workshop page RimArcho reads is the public one on steamcommunity.com.
func TestRule164W3BWorkshopPageIsPublic(t *testing.T) {
	t.Parallel()
	a := &App{}
	if got := a.workshopPageURL("123", "schinese"); got != "https://steamcommunity.com/sharedfiles/filedetails/?id=123&l=schinese" {
		t.Errorf("the Workshop page is %s", got)
	}
}
