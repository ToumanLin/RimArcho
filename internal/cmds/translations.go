package cmds

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/langpack"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func init() {
	register(&Command{Name: "translations", Summary: "the list's Mods in the game's language: their own, from a translation pack, or missing (05 §5.8)", MaxArgs: 0,
		Flags: []Flag{{Name: "missing", Help: "only enabled Mods with neither (with Workshop IDs)"}, {Name: "all", Help: "no truncation"}}, Run: translationsCmd})
	register(&Command{Name: "translations subscribe", Args: "[ref…]", Summary: "subscribe to the best Workshop translation pack of each Mod (default: every enabled Mod missing the language)",
		MaxArgs: -1, Flags: []Flag{{Name: "dry-run", Help: "show what would happen"}}, Run: translationsSubscribeCmd,
		Notes: []string{"Packs come from the translation map (steamDB required items) or, for a Mod it does not know, a Workshop title search; the one with the most subscribers wins (05 §5.8)."}})
}

// translationsSubscribeCmd subscribes to the best pack on the Workshop for each named Mod,
// or each enabled Mod that lacks the language, through subscribe workshop (13 §4.2).
func translationsSubscribeCmd(c *Ctx, a *Args) (*render.Doc, error) {
	st := c.Loadout()
	if st == nil {
		return nil, fmt.Errorf("no Game Config (archo env add)")
	}
	var mods []*store.Mod
	if len(a.Pos) == 0 {
		for _, e := range st.List {
			if m := st.Ix.ByID[e.Instance]; m != nil {
				mods = append(mods, m)
			}
		}
	}
	for _, r := range a.Pos {
		m, err := st.Ix.ResolveOne(r)
		if err != nil {
			return nil, err
		}
		mods = append(mods, m)
	}
	var ids, lines []string
	for _, m := range mods {
		offers, err := c.App.PackOffers(st.Ix, m, true)
		if err != nil {
			return nil, err
		}
		if len(offers) == 0 {
			if len(a.Pos) > 0 {
				lines = append(lines, st.Ix.Ref(m.ID)+" "+m.DisplayName()+": no translation pack found")
			}
			continue
		}
		o := offers[0]
		if !slices.Contains(ids, o.WorkshopID) {
			ids = append(ids, o.WorkshopID)
		}
		lines = append(lines, fmt.Sprintf("%s %s ← ws:%s %s (%d subscribers, %s)", st.Ix.Ref(m.ID), m.DisplayName(), o.WorkshopID, o.Title, o.Subs, o.From))
	}
	if len(ids) == 0 {
		d, root := render.New("translations subscribe: no translation pack to subscribe to")
		for _, l := range lines {
			root.Add(l)
		}
		return d, nil
	}
	op, err := c.App.SubscribeWorkshop(ids, false, a.Bool("dry-run"), app.WorkshopCalls{})
	d, err := subscriptionDoc(op, err)
	if d != nil && len(d.Nodes) > 0 {
		n := d.Nodes[0].Section("packs")
		for _, l := range lines {
			n.Add(l)
		}
	}
	return d, err
}

// translationsCmd lists the enabled Mods by where the game's language comes from, and the
// translation packs, so an agent can find what lacks a translation (13 §4.2, 05 §5.8).
func translationsCmd(c *Ctx, a *Args) (*render.Doc, error) {
	st := c.Loadout()
	if st == nil {
		return nil, fmt.Errorf("no Game Config (archo env add)")
	}
	t, err := c.App.Translations(st.Ix)
	if err != nil {
		return nil, err
	}
	on := map[string]bool{}
	var enabled []*store.Mod
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil {
			enabled = append(enabled, m)
			on[app.PackageKey(m.PackageID)] = true
		}
	}
	var own, packed, none, packs []string
	for _, m := range enabled {
		f := t.Of(m.ID)
		switch {
		case f == nil:
		case f.Tier != langpack.None:
			packs = append(packs, packLine(st, t, m, f, on))
		case !f.Text:
		case f.Own:
			own = append(own, modLine(st, m))
		case enabledPack(st, t, m, on) != "":
			packed = append(packed, modLine(st, m)+"  ← "+enabledPack(st, t, m, on))
		default:
			none = append(none, modLine(st, m)+installedPacks(st, t, m)+workshopPack(c.App, st, m))
		}
	}
	lang := t.Lang.Folder
	if t.Lang.FromGame {
		lang += " (the game's language)"
	}
	d, root := render.New(fmt.Sprintf("translations: %s; %d own, %d from a pack, %d missing, %d packs", lang, len(own), len(packed), len(none), len(packs)))
	limit := render.DefaultLimit
	if a.Bool("all") {
		limit = 0
	}
	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		n := root.Section(title)
		for i, l := range lines {
			if limit > 0 && i == limit {
				n.Addf("… %d more (archo translations --all)", len(lines)-limit)
				break
			}
			n.Add(l)
		}
	}
	section("missing (no "+t.Lang.Folder+" of its own, no enabled pack)", none)
	if !a.Bool("missing") {
		section("from a pack", packed)
		section("own", own)
		section("packs (sure, maybe: the player decides)", packs)
	}
	d.AddNext("archo config set " + app.LangSetting + " <language folder>")
	return d, nil
}

// modLine names an enabled Mod with its packageId and Workshop ID.
func modLine(st *app.LoadoutState, m *store.Mod) string {
	s := st.Ix.Ref(m.ID) + " " + m.DisplayName() + "  pkg:" + m.PackageID
	if ws := m.WorkshopID(); ws != "" {
		s += "  ws:" + ws
	}
	return s
}

// enabledPack names the enabled sure pack of m, "" when none is.
func enabledPack(st *app.LoadoutState, t *app.Translations, m *store.Mod, on map[string]bool) string {
	for _, id := range t.PacksFor(m.PackageID) {
		if pm := st.Ix.ByID[id]; pm != nil && t.Of(id).IsPack() && on[app.PackageKey(pm.PackageID)] {
			return st.Ix.Ref(pm.ID) + " " + pm.DisplayName()
		}
	}
	return ""
}

// installedPacks are the packs of m that are installed but off, for a missing Mod.
func installedPacks(st *app.LoadoutState, t *app.Translations, m *store.Mod) string {
	var out []string
	for _, id := range t.PacksFor(m.PackageID) {
		if pm := st.Ix.ByID[id]; pm != nil && t.Of(id).Tier != langpack.None {
			out = append(out, st.Ix.Ref(pm.ID)+" "+pm.DisplayName()+" ("+t.Of(id).Tier.String()+", off)")
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "  installed: " + strings.Join(out, ", ")
}

// workshopPack names the best Workshop pack the translation map (or a cached search) knows
// for m, without asking Steam (05 §5.8).
func workshopPack(a *app.App, st *app.LoadoutState, m *store.Mod) string {
	offers, err := a.PackOffers(st.Ix, m, false)
	if err != nil || len(offers) == 0 {
		return ""
	}
	s := "  workshop pack: ws:" + offers[0].WorkshopID + " " + offers[0].Title
	if n := len(offers) - 1; n > 0 {
		s += fmt.Sprintf(" (+%d more)", n)
	}
	return s
}

// packLine is an enabled pack: its tier, what it translates and whether that is on.
func packLine(st *app.LoadoutState, t *app.Translations, m *store.Mod, f *app.LangFacts, on map[string]bool) string {
	var ts []string
	for _, p := range f.Targets {
		state := "off"
		if on[p] {
			state = "on"
		} else if st.Ix.OwnOrAny(p) == nil {
			state = "not installed"
		}
		ts = append(ts, "pkg:"+p+" ("+state+")")
	}
	tier := f.Tier.String()
	if f.Player != "" {
		tier += ", your answer"
	}
	if len(ts) == 0 {
		ts = []string{"no Mod found (archo rule add translates " + st.Ix.Ref(m.ID) + " <mod>)"}
	}
	return modLine(st, m) + "  [" + tier + "] translates " + strings.Join(ts, ", ")
}
