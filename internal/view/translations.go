package view

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/langpack"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// translationItem is a translation pack's quiet hint on Can it run (05 §5.8, 16 §5): worth
// knowing, never counted, each with one press to stop it. A pack whose Mods are all off
// offers to enable them (never to disable the pack); installed packs that are off while
// their Mod is on are each offered for enabling, so with two or more the player picks.
func (b *itemBuilder) translationItem(c problemCtx) {
	st, p, nm := b.st, c.p, b.nm
	acts := []Action{}
	for _, s := range p.Suggestions {
		if tok, ok := strings.CutPrefix(s, "archo enable "); ok {
			acts = append(acts, enable(st, tok))
		}
	}
	acts = append(acts, Action{Kind: ActIgnore, Key: "I", Label: T("Do not show this again"), Refs: []string{p.Ref}, Problem: p.Ref,
		Done: T("hidden until the mod changes")})
	n := Need{Group: GroupList, Status: StatusHint, Dim: true, Mods: c.ids, Actions: acts, Evidence: c.ev}
	if p.Code == app.CodeTranslationOrphan {
		n.Mods = c.ids[:1] // the mark goes on the pack's row
		n.Text = Tf("%s translates %s, which is disabled", nm(c.x), nm(c.y))
		n.Why = T("The game loads the pack, but it has nothing to translate. Nothing is disabled.")
	} else {
		n.Text = Tf("%s has a disabled translation pack", nm(c.x))
		n.Why = T("Enable a pack to play this mod in the game language. With several, pick one.")
		if len(c.subj) > 2 {
			n.Text = Tf("%s: %d translation packs disabled", nm(c.x), len(c.subj)-1)
		}
	}
	n.Title = n.Text
	b.add(n)
}

// workshopPacksItem is the one quiet hint, worth knowing and never counted, for the enabled
// Mods that lack the language and have a translation pack on the Workshop (05 §5.8): it
// names how many, folds the Mods and their best packs (subscribers as last fetched, else
// the map's order; nothing is asked online here), and subscribes to them through the
// Workshop subscription flow. I ignores them until each Mod changes.
func (b *itemBuilder) workshopPacksItem() {
	if len(b.workshop) == 0 {
		return
	}
	st := b.st
	var ws, mods, parts []string
	var probs []*app.Problem
	refs := make([]string, 0, len(b.workshop))
	for _, p := range b.workshop {
		refs = append(refs, p.Ref)
		m := st.Ix.ByID[p.SubjectInstance()]
		if m == nil {
			continue
		}
		offers, err := b.a.PackOffers(st.Ix, m, false)
		if err != nil || len(offers) == 0 {
			continue // Steam said the map's packs are gone
		}
		o := offers[0]
		if !slices.Contains(ws, o.WorkshopID) {
			ws = append(ws, o.WorkshopID)
		}
		mods, probs = append(mods, m.ID), append(probs, p)
		title := o.Title
		if title == "" {
			title = "ws:" + o.WorkshopID
		}
		parts = append(parts, m.DisplayName()+" ← "+title)
	}
	if len(ws) == 0 {
		return
	}
	n := Need{rank: 9, Group: GroupList, Status: StatusHint, Dim: true, code: app.CodeTranslationWorkshop, Mods: mods, linkProblems: probs,
		Text:     Tf("%d enabled mods have a translation pack on the Workshop", len(mods)),
		Why:      T("Subscribe to play them in the game language. Each mod gets the pack with the most subscribers."),
		Evidence: evidenceFor(probs[0])}
	label := Tf("Subscribe to %d translation packs", len(ws))
	if len(mods) == 1 {
		n.Text = Tf("%s has a translation pack on the Workshop", TokName(st, finding.Inst(mods[0])))
	}
	if len(ws) == 1 {
		label = T("Subscribe to the translation pack")
	}
	n.Title = n.Text
	n.Actions = []Action{subscribeAction(ws, label)}
	if len(parts) > 1 {
		n.Fold, n.Parts = true, parts
		n.Actions = append(n.Actions, Action{Kind: ActFold, Key: "f", Label: T("Show which")})
	} else {
		n.Why = parts[0] + T("; ") + Fragment(n.Why)
	}
	n.Actions = append(n.Actions, Action{Kind: ActIgnore, Key: "I", Label: T("Do not show this again"), Refs: refs, Problem: refs[0],
		Done: T("hidden until the mod changes")})
	b.add(n)
}

// PackMark is how a translation pack's row looks (16 §2.5, §2.9): under its original, the
// way a Mod's copies hang under it, dimmed while the rules are not sure.
type PackMark struct {
	// Under: in Enabled, the row right above is its original (or another pack of it), so
	// it is drawn indented with └.
	Under bool `json:"under,omitempty"`
	// Maybe: the rules are not sure (a DLL or Defs too); the player says yes or no in the
	// details. Never enabled for the player.
	Maybe bool   `json:"maybe,omitempty"`
	Of    string `json:"of,omitempty"` // the original's name
}

// markPacks gives the board's rows their pack marks and lang: values. Enabled's packs hang
// under the row above when that row is what they translate.
func markPacks(a *app.App, b *Board) {
	st := b.St
	t, err := a.Translations(st.Ix)
	if err != nil {
		return
	}
	pm := a.TranslationMap()
	installed := map[string]bool{} // Workshop IDs, for the map's packs (05 §5.8)
	for _, m := range st.Ix.Mods {
		if ws := m.WorkshopID(); ws != "" {
			installed[ws] = true
		}
	}
	on := map[string]bool{} // enabled packages
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil {
			on[app.PackageKey(m.PackageID)] = true
		}
	}
	for k := range b.Cols {
		for i := range b.Cols[k] {
			it := &b.Cols[k][i]
			m := st.Ix.ByID[it.ID]
			if m == nil {
				continue
			}
			it.Pack, it.Lang = packMark(st, t, m.ID), langValue(st, t, m.ID, m.PackageID, on)
			if it.Lang == "none" || it.Lang == "own" && t.Lang.Key == langpack.English {
				if len(a.MapPacks(st.Ix, t, m, installed, pm)) > 0 {
					it.Lang, it.PackOffer = "none", true // for English: a pack on the Workshop says it is not in English
				}
			}
		}
	}
	hangUnder(st, t, b.Cols[Active])
}

// packMark is the mark of a pack (sure, confirmed or maybe) with an installed original.
func packMark(st *app.LoadoutState, t *app.Translations, id string) *PackMark {
	f := t.Of(id)
	if f == nil || f.Tier == langpack.None {
		return nil
	}
	for _, p := range f.Targets {
		if o := st.Ix.OwnOrAny(p); o != nil {
			return &PackMark{Maybe: !f.IsPack(), Of: o.DisplayName()}
		}
	}
	return nil
}

// langValue is a Mod's lang: value: its own language, an enabled pack, or neither (16 §3.7).
func langValue(st *app.LoadoutState, t *app.Translations, id, pkg string, on map[string]bool) string {
	f := t.Of(id)
	switch {
	case f == nil || !f.Ordinary() || !f.Text:
		return ""
	case f.Own:
		return "own"
	}
	for _, pid := range t.PacksFor(pkg) {
		if pm := st.Ix.ByID[pid]; pm != nil && t.Of(pid).IsPack() && on[app.PackageKey(pm.PackageID)] {
			return "pack"
		}
	}
	return "none"
}

// hangUnder marks Enabled's packs whose row above is their original, or another pack of it.
func hangUnder(st *app.LoadoutState, t *app.Translations, rows []Item) {
	for i := range rows {
		if rows[i].Pack == nil {
			continue
		}
		targets := t.Of(rows[i].ID).Targets
		for j := i - 1; j >= 0; j-- {
			m := st.Ix.ByID[rows[j].ID]
			if m == nil {
				break
			}
			if slices.Contains(targets, app.PackageKey(m.PackageID)) {
				rows[i].Pack.Under = true
				break
			}
			if rows[j].Pack == nil || !sharesTarget(t.Of(rows[j].ID).Targets, targets) {
				break
			}
		}
	}
}

func sharesTarget(a, b []string) bool {
	return slices.ContainsFunc(a, func(p string) bool { return slices.Contains(b, p) })
}

// PackSubscribeIDs are the Workshop IDs of the best translation pack of each Mod refs name
// (05 §5.8, OpPackSub), each once; the network ranks packs whose subscribers are not known.
func PackSubscribeIDs(a *app.App, refs []string) ([]string, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range refs {
		m, err := st.Ix.ResolveOne(r)
		if err != nil {
			return nil, err
		}
		offers, err := a.PackOffers(st.Ix, m, true)
		if err != nil {
			return nil, err
		}
		if len(offers) > 0 && !slices.Contains(ids, offers[0].WorkshopID) {
			ids = append(ids, offers[0].WorkshopID)
		}
	}
	return ids, nil
}

// LangValueText is a lang: value in words.
func LangValueText(v string) string {
	return T(map[string]string{"own": "Own translation", "pack": "From a translation pack", "none": "Not translated", "workshop": "A pack on the Workshop"}[v])
}

// TranslationFields are a Mod's translation rows in its details (05 §5.8, 16 §4.1): for a
// pack, the Mods it translates with their state, and the player's yes / no; for a Mod with
// text, where the game's language comes from: its own, its packs with their state, or
// missing.
//
// A Mod that lacks the language and has no installed pack lists the Workshop packs d found
// (the map, or a title search), best first, with their subscribers; the subscribe
// translation pack op subscribes to the first.
func TranslationFields(a *app.App, st *app.LoadoutState, mod *store.Mod, d *DetailData) []Field {
	t, err := a.Translations(st.Ix)
	if err != nil {
		return nil
	}
	f := t.Of(mod.ID)
	if f == nil {
		return nil
	}
	lang := languageNames([]string{t.Lang.Folder})[0]
	if !f.Ordinary() || f.Player == "no" {
		return packFields(a, st, t, mod, f, lang)
	}
	if looksLikePack(st, mod, f) {
		return []Field{{Kind: FieldTranslation, Label: T("Translates"), Value: T("No mod found that it translates"), Target: mod.ID,
			Actions: []FieldAction{{Act: ActPackPoint, Label: T("It translates…"), Arg: mod.DisplayName()}}}}
	}
	if !f.Text || langpack.Ignored(mod.PackageID) { // official content ships the game's languages
		return nil
	}
	row := Field{Kind: FieldTranslation, Label: T("Translation"), Target: mod.ID}
	// for English every Mod is its own unless a pack says otherwise: no row saying so
	if f.Own && t.Lang.Key != langpack.English {
		row.Items = []Dep{{Name: T("Own translation"), State: DepEnabled}}
	}
	for _, id := range t.PacksFor(mod.PackageID) {
		if pm := st.Ix.ByID[id]; pm != nil && t.Of(id).Tier != langpack.None {
			row.Items = append(row.Items, Dep{Name: pm.DisplayName(), State: depState(st, pm)})
		}
	}
	if len(row.Items) == 0 && d != nil {
		for i, o := range d.Packs {
			if i == maxOffers {
				break
			}
			row.Items = append(row.Items, Dep{Name: o.Title, State: DepAvailable, Count: o.Subs})
		}
	}
	if len(row.Items) == 0 {
		if f.Own { // English: no pack on the Workshop says otherwise
			return nil
		}
		row.Value = T("Not translated")
	}
	return []Field{row}
}

// maxOffers is how many Workshop packs the details list.
const maxOffers = 3

// looksLikePack: a Mod with only language folders (its category says translation) that the
// rules did not match to any Mod, so the player may point it at one.
func looksLikePack(st *app.LoadoutState, mod *store.Mod, f *app.LangFacts) bool {
	return f.Tier == langpack.None && f.Player == "" && st.Ix.CategoryFor(mod.ID).Auto == "translation"
}

func packFields(a *app.App, st *app.LoadoutState, t *app.Translations, mod *store.Mod, f *app.LangFacts, lang string) []Field {
	label := T("Translates")
	if f.Tier == langpack.Maybe {
		label = T("Translates?")
	}
	row := Field{Kind: FieldTranslation, Label: label, Target: mod.ID}
	var originals []*store.Mod
	for _, p := range f.Targets {
		if o := st.Ix.OwnOrAny(p); o != nil {
			originals = append(originals, o)
			row.Items = append(row.Items, Dep{Name: o.DisplayName(), State: depState(st, o)})
		} else {
			row.Items = append(row.Items, Dep{Name: PackageName(a, st.Ix, p), State: DepMissing})
		}
	}
	switch {
	case f.Player != "":
		if id := packRule(a, st, mod, f.Player); id != "" {
			row.Actions = []FieldAction{{Act: ActPackUndo, Label: T("Undo your answer"), Arg: id}}
		}
		if f.Player == "no" {
			row.Label, row.Items, row.Value = T("Translation"), nil, T("Not a translation pack (your answer)")
		}
	case f.Tier == langpack.Maybe && len(originals) > 0:
		row.Actions = []FieldAction{{Act: ActPackYes, Label: T("Is a translation pack"), Arg: originals[0].ID}, {Act: ActPackNo, Label: T("Is not")}}
	case len(originals) > 0:
		row.Actions = []FieldAction{{Act: ActPackNo, Label: T("Not a translation pack")}}
	default:
		row.Actions = []FieldAction{{Act: ActPackPoint, Label: T("It translates…"), Arg: mod.DisplayName()}}
	}
	out := []Field{row}
	if len(row.Items) > 1 {
		out[0].Items = row.Items[:1]
		out = append(out, Field{Kind: FieldTranslation, Label: T("Also"), Items: row.Items[1:], Target: mod.ID})
	}
	for _, o := range originals {
		if of := t.Of(o.ID); of != nil && of.Own {
			out = append(out, Field{Kind: FieldTranslationNote, Label: "", Value: Tf("%s ships %s too; the pack loads after it and wins", o.DisplayName(), lang)})
			break
		}
	}
	return out
}

// depState is an installed Mod's state in the list.
func depState(st *app.LoadoutState, m *store.Mod) string {
	if st.List.Index(m.ID) >= 0 {
		return DepEnabled
	}
	for _, e := range st.List {
		if x := st.Ix.ByID[e.Instance]; x != nil && x.LineageID == m.LineageID {
			return DepEnabled
		}
	}
	return DepDisabled
}

// packRule is the r:<n> of the player's rule behind answer ("yes": a translates rule of
// the Mod, "no": its ignore rule), "" when none is found.
func packRule(a *app.App, st *app.LoadoutState, mod *store.Mod, answer string) string {
	rs, err := a.Store.Rules(st.Ix.Env.ID)
	if err != nil {
		return ""
	}
	for _, r := range rs {
		if answer == "yes" && r.Kind == order.RuleTranslates && r.A == mod.LineageID ||
			answer == "no" && r.Kind == order.RuleIgnore && r.Target == app.TranslationRefPrefix+mod.LineageID {
			return strconv.FormatInt(r.ID, 10)
		}
	}
	return ""
}
