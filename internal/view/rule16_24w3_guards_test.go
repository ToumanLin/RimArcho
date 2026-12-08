package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// 16 §2.4: ignoring never nags: the ignore or hide action any warning gets, a Mod's version
// mute and the many-Mod version mute are one press each, with no question and no warning.
func TestRule1624w3IgnoringNeverAsks(t *testing.T) {
	SetLang("en")
	var acts []Action
	for _, it := range []Need{
		{Status: StatusWarn, Mods: []string{"m"}, linkProblems: []*app.Problem{{Ref: "p:1"}}},
		{Status: StatusErr, linkProblems: []*app.Problem{{Ref: "p:2"}}},
		{Status: StatusWarn, Title: "something to hide"},
	} {
		offerChoice(&it)
		if len(it.Actions) == 0 {
			t.Fatalf("no ignore offered: %+v", it)
		}
		acts = append(acts, it.Actions[len(it.Actions)-1])
	}
	r := versionReasonBuilder("1.6", false)(&store.Mod{PackageID: "tester.a", SupportedVersions: "1.5"})
	acts = append(acts, r.Actions...)
	acts = append(acts, versionBatch(&app.LoadoutState{MM: "1.6", Ix: &app.Index{ByID: map[string]*store.Mod{}}}, nil, false))
	for _, a := range acts {
		if !settles(a) {
			t.Errorf("not an ignore: %+v", a)
		}
		if a.Confirm != "" || a.Warn != "" {
			t.Errorf("%s asks before ignoring: confirm %q warn %q", a.Kind, a.Confirm, a.Warn)
		}
	}
}
