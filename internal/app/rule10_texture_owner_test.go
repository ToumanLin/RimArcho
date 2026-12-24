package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/textures"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule10TexturesOnlyThisGamesCopies: optimising textures writes DDS only into the current
// game's own Mods/ and the shared Mod folders (10 §2). The copy of the same Mod in another
// registered game's Mods/ (in the index since 07 §1.7) is skipped with the reason, and so is a
// shared folder while a registered RimWorld 1.7 game also sees it (ErrGame17Textures). The
// Textures page's row says why in a few words.
func TestRule10TexturesOnlyThisGamesCopies(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, version string
		sharedSkipped bool
	}{{"Game17", "1.7.5028 rev100", true}, {"Game16b", "1.6.4633 rev1261", false}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, _, ws := texSetup(t)
			own := filepath.Join(e.Game, "Mods", "Local Tex")
			e.WriteMod(own, testkit.Sample("tester.localtex", "Local Tex"))
			texPNG(t, filepath.Join(own, "Textures", "L.png"), 64, 64)
			g2 := e.OtherGame(c.name, c.version)
			other := filepath.Join(g2, "Mods", "Local Tex")
			e.WriteMod(other, testkit.Sample("tester.localtex", "Local Tex"))
			texPNG(t, filepath.Join(other, "Textures", "L.png"), 64, 64)
			only := filepath.Join(g2, "Mods", "Only There")
			e.WriteMod(only, testkit.Sample("tester.onlythere", "Only There"))
			texPNG(t, filepath.Join(only, "Textures", "O.png"), 64, 64)
			e.MustRun("env", "add", "other", "--game", g2, "--saves", "own")
			e.MustRun("env", "use", "other")
			scanNow(t, e)
			e.MustRun("env", "use", "main")
			scanNow(t, e)
			// The other game's Mod enabled here is linked into this game's Mods/; its folder
			// is still the other game's.
			e.MustRun("enable", "pkg:tester.onlythere")
			e.MustRun("save")
			scanNow(t, e)

			st, err := e.App.TextureStatus(nil, app.TexAll, textures.Options{})
			if err != nil {
				t.Fatal(err)
			}
			skipped := map[string]string{}
			for _, m := range st.Mods {
				skipped[m.Dir] = m.Err
			}
			r, err := e.App.OptimizeTextures(app.TextureRun{Scope: app.TexAll})
			if err != nil {
				t.Fatal(err)
			}
			if !exists(filepath.Join(own, "Textures", "L.dds")) {
				t.Fatal("this game's own copy was not converted")
			}
			for _, p := range []string{filepath.Join(other, "Textures", "L.dds"), filepath.Join(only, "Textures", "O.dds")} {
				if exists(p) {
					t.Fatalf("wrote into the other game's Mods/: %s", p)
				}
			}
			if got := exists(filepath.Join(ws, "Textures", "Things", "A.dds")); got == c.sharedSkipped {
				t.Fatalf("Workshop folder converted = %v with a %s game registered", got, c.version)
			}
			reasons := 0
			for _, m := range r.Mods {
				if m.Err == "" {
					continue
				}
				reasons++
				if !strings.HasPrefix(m.Err, "skipped: ") || skipped[m.Dir] != m.Err {
					t.Fatalf("%s: reason %q, status said %q", m.Dir, m.Err, skipped[m.Dir])
				}
				// the Textures page's row says why, naming the other game (board cmxo1nzyasrhx)
				if row := view.TextureRowOf(m); row.Skip == "" || row.SkipWhy == "" || m.Skip.Game == "" || !strings.Contains(row.Skip, m.Skip.Game) {
					t.Fatalf("%s: the page's row says %q / %q for %+v", m.Dir, row.Skip, row.SkipWhy, m.Skip)
				}
			}
			if want := map[bool]int{true: 3, false: 2}[c.sharedSkipped]; reasons != want {
				t.Fatalf("%d skipped copies, want %d: %+v", reasons, want, r.Mods)
			}
			// with nothing left to convert the page's sum says why too, not only the rows
			// (pre-release run of 2026-12-23: 136,465 PNGs and "Nothing to convert")
			page, err := view.TexturePageOf(e.App, app.TexAll, 100)
			if err != nil {
				t.Fatal(err)
			}
			if page.Convert != 0 || len(page.EstFacts) < 2 || !strings.HasPrefix(page.EstFacts[1], "Left alone: ") {
				t.Fatalf("%d to convert, the page says %q", page.Convert, page.EstFacts)
			}
			targets, err := e.App.TextureTargets(nil, app.TexAll)
			if err != nil {
				t.Fatal(err)
			}
			pageSkips := 0
			for _, tg := range targets {
				if tg.Skip.Kind != "" {
					pageSkips++
				}
			}
			if pageSkips != reasons {
				t.Fatalf("the Textures page skips %d copies, the run %d", pageSkips, reasons)
			}
		})
	}
}
