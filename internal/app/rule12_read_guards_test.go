package app_test

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 12 §1.1 (SV2): reading saves never changes them: listing, the full read, the content
// attribution, the load check and the Play review leave every save's bytes and
// modification time as they were.
func TestRule12ReadsLeaveSavesUnchanged(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	at := e.Now().Add(-time.Hour)
	var paths []string
	for _, n := range []string{"Fort 1.rws", "Fort 2.rws", "Autosave-1.rws"} {
		paths = append(paths, e.WriteSave(n, testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.gone"}, Faction: "Fort", Seed: "s", PRV: 1, ModTime: at,
			Body: `<maps><li><things><thing Class="ThingWithComps"><def>Steel</def></thing></things></li></maps>`}))
	}
	type stamp struct {
		b   []byte
		mod time.Time
	}
	before := map[string]stamp{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		before[p] = stamp{b, fi.ModTime()}
	}
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.IndexSaves(l.IndexOrder(nil), nil); err != nil {
		t.Fatal(err)
	}
	l, err = e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range l.Saves() {
		if _, err := e.App.SaveFacts(s, true); err != nil {
			t.Fatal(err)
		}
		if _, err := e.App.SaveContent(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.App.SaveReview(l.Colonies, app.ReviewOpts{Read: true}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("saves", "show", "Fort 2")
	e.MustRun("saves", "list")
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b, before[p].b) || !fi.ModTime().Equal(before[p].mod) {
			t.Errorf("%s changed by reading: mtime %v -> %v, %d -> %d bytes", p, before[p].mod, fi.ModTime(), len(before[p].b), len(b))
		}
	}
}
