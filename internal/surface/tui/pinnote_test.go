package tui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-runewidth"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.9: on the Updates page the first p says what the list does and which key goes on,
// within 100 cells in every language (only the name at the end may be cut), before the
// second p backs the version up.
func TestPinSaysWhatTheListDoesBeforeTheSecondPress(t *testing.T) {
	defer view.SetLang("en")
	for _, c := range []struct {
		enabled bool
		want    string
	}{
		{true, "The current list will use the new backup"},
		{false, "The current list stays as it is"},
	} {
		e := testkit.New(t)
		e.AddWorkshop("1001", testkit.Sample("tester.a", "Alpha"))
		active := []string{"ludeon.rimworld"}
		if c.enabled {
			active = append(active, "tester.a")
		}
		e.WriteModsConfig("1.6.4633 rev1261", active...)
		e.AddEnv(false)
		e.MustRun("scan")
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		id := ""
		for _, m := range st.Ix.Mods {
			if m.WorkshopID() == "1001" {
				id = m.ID
			}
		}
		b, _ := json.Marshal(app.SourceCheck{At: e.Now(), Result: "check complete", Latest: map[string]int64{id: time.Now().Add(240 * time.Hour).Unix()}})
		if err := e.App.Store.SetMeta("subscriptions:check:"+st.Ix.Env.Name+":workshop", string(b)); err != nil {
			t.Fatal(err)
		}
		copies := func() int {
			got, _ := filepath.Glob(filepath.Join(e.Root, "LocalAppData", "RimArcho", "locked", "*"))
			return len(got)
		}
		for _, lang := range []string{"zh", "ja", "ko", "ru", "en"} {
			view.SetLang(lang)
			m := direct(t, e, 100, 34)
			key(m, runes("c"))
			for i := 0; i < 8 && m.armed == nil; i++ {
				key(m, runes("p"))
				if m.armed == nil {
					key(m, runes("j"))
				}
			}
			if m.armed == nil {
				t.Fatalf("%s: p armed nothing", lang)
			}
			line := m.statusLine()
			before, _, named := strings.Cut(m.status, "Alpha")
			if cells := runewidth.StringWidth(before) + 2; !strings.Contains(line, view.T(c.want)) || !named || cells > 100 || !strings.HasPrefix(strings.TrimSpace(before[strings.LastIndex(before, "  "):]), strings.TrimSpace(strings.Split(view.T("p again: back up %s"), "%s")[0])) {
				t.Errorf("%s (%d cells): %q", lang, cells, m.status)
			}
			if copies() != 0 {
				t.Fatal("the first p made a copy")
			}
			if lang == "en" {
				key(m, runes("p"))
			}
		}
		if copies() != 1 {
			t.Fatalf("%d copies after the second p", copies())
		}
		after, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		uses := false
		for _, x := range after.List {
			uses = uses || after.Ix.ByID[x.Instance].SourceLabel == app.LockLabel
		}
		if uses != c.enabled {
			t.Fatalf("said %q, but the list uses the backup: %v", c.want, uses)
		}
	}
}

// Every line of one copy leaves room for the key at 100 cells, in every language.
func TestPinLinesFitBesideTheKey(t *testing.T) {
	defer view.SetLang("en")
	for _, lang := range []string{"zh", "ja", "ko", "ru", "en"} {
		view.SetLang(lang)
		for _, c := range [][2]string{
			{"The current list will use the new backup", "Workshop updates do not change it"},
			{"The current list will use the new backup", "Later updates do not change it"},
			{"The current list stays as it is", "Workshop updates do not change the backup"},
			{"The current list stays as it is", "Later updates do not change the backup"},
			{"The current list stays as it is, because the game would not load the new backup", ""},
		} {
			line := view.T(c[0])
			if c[1] != "" {
				line = view.Tf("%s. %s.", line, view.T(c[1]))
			}
			prompt, _, _ := strings.Cut(view.T("p again: back up %s"), "%s")
			line += "  " + strings.TrimSpace(prompt)
			if cells := runewidth.StringWidth(line) + 2; cells > 100 {
				t.Errorf("%s (%d cells): %q", lang, cells, line)
			}
		}
	}
}
