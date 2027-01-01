package view

import (
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/analyze"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// itemBuilder turns a problem set into Can it run's items (buildItems): the per-problem
// items as it walks the list, then the folded and list-wide ones.
type itemBuilder struct {
	a  *app.App
	st *app.LoadoutState
	ps *app.ProblemSet

	// what disabling one of two conflicting mods leaves without a requirement (disableOne),
	// read once for all of them
	deps *app.Dependents

	out         []Need
	cur         string // the code of the problem being turned into an item
	linkProblem *app.Problem

	parentSeen   map[string]bool
	parentGroups map[string][]*app.Problem
	versions     []*app.Problem
	// patch.no-match with no inactive target, by subject mod: one row mark each (16 §5)
	patchOrder []string
	patchOther map[string][]*app.Problem
	order      []Need                    // order.violated: folded into one item when there are several
	weak       []Need                    // order.violated of weak or harmless constraints: one dimmed item (08 §1.3)
	workshop   []*app.Problem            // translation.workshop: one quiet item (05 §5.8)
	logs       map[string][]*app.Problem // current log problems by subject mod ("" unattributed)
	// A mod's patches that miss the same inactive target, and its definitions whose parent
	// is missing, are one item each: one action covers them all (16 §5's merge rule).
	mergeKeys []string
	merges    map[string]*mergedNeed
	// Unresolved entries are grouped by whether an installed copy can be used;
	// a mod needing one of them is covered by the same item.
	missingInfo                     map[string]app.MissingMod
	missing, installed, downloading []missingEntry
	missingOwners                   map[string][]ModOwner
	inList                          map[string]bool
	// standIns: the stand-in action of each missing package (standInAction), read once
	// per build: one Mod missing for 600 others compared the whole list 600 times (18 �2
	// "Common operations": 2.4 s of a toggle that disabled Harmony on a 5,319-Mod home)
	standIns map[string]standIn
}

type standIn struct {
	act Action
	ok  bool
}

// depActions: a missing dependency's own action first, then an enabled mod in its place when
// one looks like a replacement (read once per package and name), then ignore.
func (b *itemBuilder) depActions(p *app.Problem, first Action, pkg, name string) []Action {
	key := pkg + "|" + name
	s, seen := b.standIns[key]
	if !seen {
		s.act, s.ok = standInAction(b.st, pkg, name)
		if b.standIns == nil {
			b.standIns = map[string]standIn{}
		}
		b.standIns[key] = s
	}
	acts := []Action{first}
	if s.ok {
		a := s.act
		a.Options = slices.Clone(a.Options)
		acts = append(acts, a)
	}
	return append(acts, ignoreDep(p))
}

// mergedNeed is one item standing for several problems of one mod (16 §5's merge rule).
type mergedNeed struct {
	n    Need
	x, y string
	srcs []string
}

// missingEntry is one list entry that is not installed.
type missingEntry struct {
	pkg, ws, name string
	ref           string // the list row's ref (pkg:<entry>), which keys its icon's reason
	n             Need
}

// problemCtx is what every per-problem item reads of its problem.
type problemCtx struct {
	p    *app.Problem
	subj []string
	x, y string
	ids  []string
	s    int
	ev   *Evidence
}

// newItemBuilder prepares the indexes the per-problem items read.
func newItemBuilder(a *app.App, st *app.LoadoutState, ps *app.ProblemSet, missingMods []app.MissingMod) *itemBuilder {
	b := &itemBuilder{a: a, st: st, ps: ps,
		parentSeen: map[string]bool{}, parentGroups: map[string][]*app.Problem{},
		patchOther: map[string][]*app.Problem{}, logs: map[string][]*app.Problem{},
		merges: map[string]*mergedNeed{}, missingInfo: map[string]app.MissingMod{},
		missingOwners: map[string][]ModOwner{}, inList: map[string]bool{}}
	for _, p := range ps.List {
		if p.Code == "def.parent-missing" {
			b.parentGroups[p.SubjectInstance()] = append(b.parentGroups[p.SubjectInstance()], p)
		}
	}
	for _, m := range missingMods {
		b.missingInfo[strings.ToLower(m.PackageID)] = m
	}
	for _, e := range st.List {
		if e.Missing != "" {
			b.inList[dependencyTarget(st, "pkg:"+e.Missing)] = true
		}
	}
	return b
}

// nm is a token's display name, the Workshop's when the mod is known only by package id.
func (b *itemBuilder) nm(tok string) string {
	name := TokName(b.st, tok)
	if pkg, ok := strings.CutPrefix(tok, "pkg:"); ok && name == strings.ToLower(pkg) {
		if w, ok := b.a.WorkshopFor(pkg); ok && w.Name != "" {
			return w.Name
		}
	}
	return name
}

// dependents lists the mods that need id, reading the dependents once.
func (b *itemBuilder) dependents(id string) []*store.Mod {
	if b.deps == nil {
		d, err := b.a.NewDependents(b.st)
		if err != nil {
			return nil
		}
		b.deps = d
	}
	return b.deps.Of([]string{id})
}

// add appends an item, giving it the current problem's code and link.
func (b *itemBuilder) add(n Need) {
	if n.code == "" {
		n.code = b.cur
	}
	if b.linkProblem != nil {
		n.linkProblems = append(n.linkProblems, b.linkProblem)
	}
	b.out = append(b.out, n)
}

// merge adds n to the merged item under key, starting it when it is the first.
func (b *itemBuilder) merge(key, x, y string, n Need) {
	m := b.merges[key]
	if m == nil {
		n.code = b.cur
		m = &mergedNeed{n: n, x: x, y: y}
		b.merges[key] = m
		b.mergeKeys = append(b.mergeKeys, key)
	}
	if n.Evidence != nil {
		m.srcs = append(m.srcs, n.Evidence.Source)
	}
	m.n.linkProblems = append(m.n.linkProblems, b.linkProblem)
}

// buildItems is Can it run's items, sorted by group and rank.
func buildItems(a *app.App, st *app.LoadoutState, ps *app.ProblemSet, missingMods []app.MissingMod) []Need {
	b := newItemBuilder(a, st, ps, missingMods)
	for _, p := range ps.List {
		b.problem(p)
	}
	b.patchItems()
	// what is added from here on says its own code: cur is the last problem's
	b.cur, b.linkProblem = "", nil
	b.missingOwnersOf()
	b.installedItem()
	b.downloadingItem()
	b.missingItem()
	b.mergedItems()
	b.weakItem()
	b.workshopPacksItem()
	b.orderItem()
	b.versionItem()
	if len(ps.Muted) > 0 {
		b.add(mutedVersionsNeed(st, ps.Muted))
	}
	if v := env.MajorMinor(st.FileVersionMismatch()); v != "" {
		b.add(Need{rank: 6, Group: GroupList, Text: Tf("The list was saved for %s, and the game resets it on start. Launching from RimArcho or saving once saves it for the current version.", v),
			Actions: []Action{{Kind: ActSave, Key: "w", Label: T("Save")}}, Counted: true, Status: StatusWarn,
			Title: Tf("The list was saved for %s", v), Why: T("The game resets it when it starts. Saving once fixes that."), Evidence: evidence(EvInferred, Tf("ModsConfig.xml says %s", v))})
	}
	b.lastRunItems()
	b.confirmItems()
	out := b.out
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return out[i].rank < out[j].rank
	})
	return out
}

// problem files one problem: a log problem by its mod, a version problem for the list-wide
// item, anything the player can act on as its item.
func (b *itemBuilder) problem(p *app.Problem) {
	if p.Log != nil {
		if !p.Log.Stale() && (p.Severity == finding.Error || p.Severity == finding.Warning) {
			b.logs[p.SubjectInstance()] = append(b.logs[p.SubjectInstance()], p)
		}
		return
	}
	if p.Code == "version.unsupported" {
		b.versions = append(b.versions, p)
		return
	}
	// A cycle is info (the corpus saw no effect, 05 §4.3), but only the player can resolve
	// it: listed with its actions, dimmed and not counted. So are weak order preferences
	// (folded) and a mod's own known error (a note): the player sees them, they are not
	// what stops the game.
	if p.Severity != finding.Error && p.Severity != finding.Warning &&
		p.Code != "order.cycle" && p.Code != "order.violated" && p.Code != "mod.known-error" &&
		p.Code != "dep.observed-missing" && p.Code != "combo.known-bad" && p.Code != app.CodeSecurityNetwork &&
		p.Code != app.CodeIncompatBridged && p.Code != app.CodeTranslationOrphan && p.Code != app.CodeTranslationAvailable &&
		p.Code != app.CodeTranslationWorkshop {
		return // info: technical information only (16 §5)
	}
	if p.Code == "combo.known-bad" && app.IsCosmetic(p.Finding) {
		return // a missing sound or texture is no reason to disable a Mod
	}
	if p.Code == app.CodeTranslationWorkshop {
		b.workshop = append(b.workshop, p)
		return
	}
	b.cur = p.Code
	b.linkProblem = p
	c := problemCtx{p: p, subj: subjects(p), s: StatusWarn, ev: evidenceFor(p)}
	if len(c.subj) > 0 {
		c.x = c.subj[0]
	}
	if len(c.subj) > 1 {
		c.y = c.subj[1]
	}
	c.ids = instIDs(c.subj)
	if p.Severity == finding.Error {
		c.s = StatusErr
	}
	b.item(c)
}

// item turns one actionable problem into its item, by code.
// modsNeeds make the items for a Mods/ entry in the way of the list's links.
var modsNeeds = map[string]func(*app.LoadoutState, *app.Problem, []string) Need{
	app.CodeCopyInTheWay: copyInTheWayNeed,
	app.CodeMonitorOther: monitorOtherNeed,
}

func (b *itemBuilder) item(c problemCtx) {
	st, p, x, y, ids, s, ev, nm := b.st, c.p, c.x, c.y, c.ids, c.s, c.ev, b.nm
	if p.Code == app.CodeSecurityNetwork {
		b.networkItem(c) // worth knowing (05 §5.7)
		return
	}
	if strings.HasPrefix(p.Code, "security.") {
		b.securityItem(c) // 05 §5.7
		return
	}
	if f := modsNeeds[p.Code]; f != nil { // what Mods/ holds beside the list's links (09 §3)
		b.add(f(st, p, ids))
		return
	}
	switch p.Code {
	case app.CodeCoreMissing:
		if strings.HasPrefix(x, "pkg:") { // not installed either: sorting cannot add it (audit, GitHub #59)
			b.add(Need{rank: 0, Group: GroupList, Text: T("Core is not installed"), Counted: true, Status: s,
				Title: T("Core is not installed"), Why: T("The game's own files are incomplete. Let Steam verify the game's files."), Evidence: ev})
			break
		}
		b.add(Need{rank: 0, Group: GroupList, Text: T("Core is not in the list"), Actions: []Action{sortAction()}, Counted: true, Status: s, Mods: ids,
			Title: T("Core is not in the list"), Why: T("The game resets its mod list when it starts and loads Core alone. Sorting adds Core."), Evidence: ev})
	case "official.order":
		b.add(Need{rank: 0, Group: GroupList, Text: T("Core and the DLCs must come first in the list"), Actions: []Action{sortAction()}, Counted: true, Status: s,
			Title: T("Core and the DLCs are out of place"), Why: T("Core and the DLCs must come first in the list"), Evidence: ev})
	case "order.violated":
		b.orderViolated(c)
	case "mod.known-error":
		// The mod's own problem (05 §4.3): whatever else is enabled, shared logs show it.
		b.add(Need{rank: 9, Group: GroupConflict, Text: Tf("%s has a known error of its own", nm(x)),
			Actions: []Action{problemAction(p.Ref)}, Mods: ids, Status: StatusWarn, Dim: true,
			Title: Tf("%s has a known error of its own", nm(x)), Why: T("Not specific to this list: shared logs show it with any other mods. An update may fix it."), Evidence: ev})
	case "order.cycle":
		if strings.HasPrefix(p.Key, "official:") { // no cycle: a rule against the official order (audit, GitHub #59)
			b.add(Need{rank: 2, Group: GroupList, Text: T("Sorting keeps Core and the DLCs first and sets aside a rule against that"),
				Actions: []Action{cycleView(st, p)}, Counted: false, Dim: true, Mods: ids,
				Why: cycleResolution(st, p), Evidence: ev})
			break
		}
		b.add(Need{rank: 2, Group: GroupList, Text: Tf("%d mods in a cycle · sorting keeps the strongest constraints", len(c.subj)),
			Actions: []Action{cycleView(st, p)}, Counted: false, Dim: true, Mods: ids,
			Why: cycleResolution(st, p), Evidence: ev})
	case "pkg.duplicate-active":
		b.add(Need{rank: 3, Group: GroupList, Text: Tf("%s is enabled twice", nm(x)), Actions: []Action{keepOne(st, ids)}, Counted: true, Mods: ids, Status: s,
			Why: T("The game loads only one of them. Choose which."), Evidence: ev})
	case "entry.missing":
		b.entryMissing(c)
	case "mod.replaced":
		b.modReplaced(c)
	case "dll.api-missing":
		// built against another game or framework version (05 §5.3 "Missing game API"):
		// the game loads it and throws when that code runs; an update of the mod is the fix
		text, why := Tf("%s uses game code that is not there", nm(x)), T("Its DLL was built for another version. The game shows an error when that code runs. An update of the mod usually fixes it.")
		if y != "" { // the code is missing from another Mod, not (only) the game (audit, GitHub #59)
			game := slices.ContainsFunc(p.Evidence, func(e finding.Evidence) bool { return strings.Contains(e.Text, "(the game)") })
			text, why = Tf("%s uses code that %s does not have", nm(x), nm(y)), Tf("Its DLL was built against another version of %s, so the game shows an error when that code runs. Updating either usually fixes it.", nm(y))
			if game {
				text = Tf("%s uses code that the game and %s do not have", nm(x), nm(y))
			}
		}
		b.add(Need{rank: 4, Group: GroupList, Text: text,
			Actions: []Action{disable(st, x, T("Disable")), viewAction(T("See what's missing"), "problems", "show", p.Ref)}, Counted: true, Mods: ids, Status: s,
			Title: text, Why: why, Evidence: ev})
	case "def.refs-missing":
		b.refsMissing(c)
	case "dll.api-order":
		b.apiOrder(c)
	case "dll.built-in-mod":
		// the game has x built in; only x's older bundled library still loads, first, and
		// breaks y: disable x (05 §4.3; its loadBefore puts it back first, so no move)
		text := Tf("%s is built into the game: disable it", nm(x))
		b.add(Need{rank: 4, Group: GroupList, Text: text,
			Actions: []Action{disable(st, x, T("Disable")), viewAction(T("See what's missing"), "problems", "show", p.Ref)}, Counted: true, Mods: ids, Status: s,
			Title: text, Why: Tf("This game version runs its own copy of %s. Only the older library it bundles still loads, before the newer one %s needs.", nm(x), nm(y)), Evidence: ev})
	case "mod.unloadable":
		// each cause says itself (GitHub #59): one sentence for five causes said nothing
		// (the bold line, also on a folded row, says the cause)
		cause, why := Fragment(T("The game can't load it")), T("It is enabled, but the game skips it. Disabling it changes nothing in play.")
		if m := st.Ix.ByID[finding.InstID(x)]; m != nil {
			// another Mod with the same package id loads instead, so disabling this one
			// disables both; unsubscribing the other one is the fix
			if uc, w := app.UnloadableCause(st, m); uc == app.CauseDuplicate && st.Ix.ByID[w] != nil {
				b.samePackageItem(c, m, st.Ix.ByID[w])
				break
			}
			cause = unloadableFragment(st, m)
			if c, _ := app.UnloadableCause(st, m); c == app.CauseNotInSubscriptions {
				why = T("Steam was not running to check: if Steam still has it subscribed, the game loads it. Start Steam and rescan.")
			}
		}
		text := Tf("The game cannot load %s: %s", nm(x), cause)
		b.add(Need{rank: 4, Group: GroupList, Text: text, Actions: []Action{disable(st, x, T("Disable"))}, Counted: true, Mods: ids, Status: s,
			Title: text, Why: why, Evidence: ev})
	case "dep.missing":
		b.depMissing(c)
	case "dep.inactive":
		b.add(Need{Group: GroupDeps, Target: dependencyTarget(st, y), RequiredBy: owners(st, x), Text: Tf("%s needs %s · %s is disabled", nm(x), nm(y), nm(y)), Actions: b.depActions(p, enable(st, y), dependencyTarget(st, y), nm(y)), Counted: true, Mods: ids, Status: s,
			Title: Tf("Missing dependency: %s", nm(y)), Why: Tf("%s needs it, but it is not enabled.", nm(x)), Evidence: ev})
	case "dep.observed-missing": // undeclared, seen in shared logs (internal/known)
		b.depObservedMissing(c)
	case app.CodeTranslationOrphan, app.CodeTranslationAvailable:
		b.translationItem(c)
	case "combo.known-bad":
		b.comboKnownBad(c)
	case "patch.no-match":
		b.patchNoMatch(c)
	case "incompat.active":
		b.add(Need{Group: GroupConflict, Text: Tf("%s is incompatible with %s", nm(x), nm(y)), Actions: []Action{disableOne(st, b.dependents, x, y)}, Counted: true, Mods: ids, Status: s,
			Why: T("The author of one of them says so. With both enabled there may be problems. If you see any, disable one."), Evidence: ev})
	case app.CodeIncompatBridged:
		b.incompatBridged(c)
	case "mod.pinned":
		b.add(Need{Group: GroupHidden, Text: Tf("%s uses a backup version · the Workshop version has updated since", nm(x)),
			Actions: []Action{viewAction(T("See what changed"), "mod", TokRef(st, y), "--diff", TokRef(st, x)), unpin(st, x)}, Counted: true, Mods: ids, Status: s,
			Title: Tf("%s: the Workshop has a newer version", nm(x)), Why: T("The list uses a backup version. See what changed, or use the Workshop version."), Evidence: ev})
	case "texture.stale":
		b.textureStale(c)
	case "mod.hidden-residue":
		b.add(Need{Group: GroupHidden, Text: Tf("%s is hidden and unsubscribed · folder left over", nm(x)),
			Actions: []Action{trash(st, x)}, Counted: true, Mods: ids, Status: s,
			Title: Tf("%s is left over", nm(x)), Why: T("It is hidden and no longer subscribed. Its folder still takes space."), Evidence: ev})
	case "mod.hidden":
		b.add(Need{Group: GroupHidden, Text: Tf("%s is hidden from the game (probably by another mod manager)", nm(x)),
			Actions: []Action{keepHidden(p), unhide(st, x), trash(st, x)}, Counted: true, Mods: ids, Status: s,
			Title: Tf("%s is hidden from the game", nm(x)), Why: T("Probably done by another mod manager. Keep it hidden, unhide it, or recycle it."), Evidence: ev})
	case app.CodePackLinks:
		b.add(packLinksNeed(p))
	case app.CodeModsDuplicate:
		b.modsDuplicate(c)
	case "def.parent-missing":
		b.parentMissing(c)
	default:
		// Harmony warnings without log evidence, overlapping Defs and patches whose target
		// is simply absent stay in the technical information (16 §5).
	}
}

// refsMissing: x's XML names Defs, classes or fields that are not there (05 §5.2 "Broken
// references"). The game says so for each and goes on, so this is a warning; when y, an
// installed Mod that is not enabled, has some of them, enabling it comes first. Else the
// details do: most such Mods play on, so disabling is not the first thing offered.
func (b *itemBuilder) refsMissing(c problemCtx) {
	st, p, x, y := b.st, c.p, c.x, c.y
	text := Tf("%s refers to things that are not there", b.nm(x))
	why := T("The game shows an error for each of them when it starts and leaves that part out. An update of the mod usually fixes it.")
	see := problemAction(p.Ref)
	see.Label = T("See what's missing")
	acts := []Action{see, disable(st, x, T("Disable"))}
	if m := st.Ix.ByID[finding.InstID(y)]; m != nil && st.Position(m.ID) == 0 {
		if cause, _ := app.UnloadableCause(st, m); cause == "" {
			why = Tf("%s has some of them, but is not enabled.", b.nm(y))
			acts = []Action{enable(st, y), see}
		}
	}
	b.add(Need{rank: 4, Group: GroupList, Text: text, Actions: acts,
		Mods: c.ids, Status: c.s, Title: text, Why: why, Evidence: c.ev})
}

// orderViolated keeps an order constraint for the folded order item, or the weak one.
// apiOrder: x's DLL needs a newer copy of a library than the one y (an older copy) gives,
// because y loads first; the copy of the last subject has it (05 §4.3 dll.api-order). The
// fix is the order or an update of y, never disabling x.
func (b *itemBuilder) apiOrder(c problemCtx) {
	// subjects: the Mod, the Mod whose copy wins (left out when it is the Mod itself), the Mod
	// with the newer copy
	st, p, x, nm := b.st, c.p, c.x, b.nm
	y, newer := x, c.y
	if len(c.subj) > 2 {
		y, newer = c.y, c.subj[2]
	}
	if newer == "" {
		newer = y
	}
	acts := []Action{}
	if newer != y {
		acts = append(acts, Action{Kind: ActMove, Key: "m", Label: Tf("Move %s after %s", nm(y), nm(newer)), Refs: []string{TokRef(st, y)}, After: TokRef(st, newer), Undo: true})
	}
	acts = append(acts, viewAction(T("See what's missing"), "problems", "show", p.Ref))
	b.add(Need{rank: 4, Group: GroupList, Text: Tf("%s needs a newer library than the one %s loads first", nm(x), nm(y)),
		Actions: acts, Counted: true, Mods: c.ids, Status: c.s,
		Title: Tf("%s needs a newer library than the one %s loads first", nm(x), nm(y)),
		Why:   Tf("%s has the newer copy. Loading it first, or an update of %s, usually fixes it.", nm(newer), nm(y)), Evidence: c.ev})
}

// parentMissing is one item for a Mod's every added thing whose base content is missing.
func (b *itemBuilder) parentMissing(c problemCtx) {
	if b.parentSeen[c.x] {
		return
	}
	b.parentSeen[c.x] = true
	group := b.parentGroups[c.p.SubjectInstance()]
	n := parentNeed(b.st, group, c.p)
	for _, q := range group {
		if q != c.p { // add links p; Ignore stops every one the item counts
			n.linkProblems = append(n.linkProblems, q)
		}
	}
	b.add(n)
}

func (b *itemBuilder) orderViolated(c problemCtx) {
	st, p, x, y, nm := b.st, c.p, c.x, c.y, b.nm
	if p.Severity == finding.Info {
		b.weak = append(b.weak, Need{Text: Tf("%s should load after %s", nm(x), nm(y)), Mods: c.ids})
		b.weak[len(b.weak)-1].linkProblems = []*app.Problem{p}
		return
	}
	b.order = append(b.order, Need{rank: 1, Group: GroupList, code: p.Code, Text: Tf("%s should load after %s", nm(x), nm(y)), Actions: []Action{{Kind: ActMove, Key: "m", Label: Tf("Move %s after %s", nm(x), nm(y)), Refs: []string{TokRef(st, x)}, After: TokRef(st, y), Undo: true}, sortAction()}, Counted: true, Mods: c.ids, Status: c.s,
		Why: T("In the wrong order this mod may not work. Sorting fixes it."), Evidence: c.ev})
	b.order[len(b.order)-1].linkProblems = []*app.Problem{p}
}

// entryMissing files a list entry that is not installed: usable copy, downloading or missing.
func (b *itemBuilder) entryMissing(c problemCtx) {
	st, p := b.st, c.p
	pkg := strings.TrimPrefix(c.x, "pkg:")
	look := Action{Kind: ActOpenURL, Key: "o", Label: T("Look for it in the Workshop"), URL: WorkshopSearch(pkg), Done: T("Opened the Workshop page")}
	for _, sg := range p.Suggestions {
		if u, ok := strings.CutPrefix(sg, "subscribe: "); ok { // steamDB knows the item (08 §2.3)
			look.Label, look.URL = T("Open in the Workshop"), u
		}
	}
	me := missingEntry{pkg: pkg, name: pkg, ref: c.x, n: Need{rank: 4, Group: GroupList, code: p.Code, Text: Tf("%s is in the list but not installed", pkg),
		Actions: []Action{look, removeEntry(st, "pkg:"+pkg)}, Counted: true, Status: c.s,
		Title: Tf("Not installed: %s", pkg), Why: T("The list has it, but no mod folder does"), Evidence: c.ev}}
	me.n.linkProblems = []*app.Problem{p}
	if w, ok := b.missingInfo[strings.TrimSuffix(strings.ToLower(pkg), "_steam")]; ok {
		me.ws = w.WorkshopID
		if w.Name != "" {
			me.name = w.Name
			me.n.Text = Tf("%s is in the list but not installed", w.Name)
			me.n.Title = Tf("Not installed: %s", w.Name)
		}
		if w.CanEnable {
			me.pkg = w.PackageID
			b.installed = append(b.installed, me)
			return
		}
		if w.Downloading { // Steam is not done with it yet (04 §1.6)
			me.n.Status = StatusWarn
			me.n.Text = Tf("%s is still downloading in Steam", me.name)
			me.n.Title = Tf("Still downloading: %s", me.name)
			me.n.Why = T("Subscribed in Steam, but its folder is not complete yet. RimArcho reads it once Steam is done.")
			me.n.Actions = []Action{look, removeEntry(st, "pkg:"+pkg)}
			b.downloading = append(b.downloading, me)
			return
		}
	}
	if officialPkg(c.x) { // a DLC: no Workshop page to look for (audit, GitHub #59)
		if me.name == pkg {
			me.name = dlcName(pkg)
		}
		me.n.Text = Tf("The list has the %s DLC, but it is not installed", me.name)
		me.n.Title = Tf("Missing DLC: %s", me.name)
		me.n.Why = T("DLCs come from Steam, not the Workshop")
		me.n.Actions = []Action{removeEntry(st, "pkg:"+pkg)}
	}
	b.missing = append(b.missing, me)
}

// modReplaced is the item of a mod with a maintained replacement.
func (b *itemBuilder) modReplaced(c problemCtx) {
	st, p, x, y, nm := b.st, c.p, c.x, c.y, b.nm
	name := y
	if mt := replacedRe.FindStringSubmatch(p.Claim); mt != nil {
		name = mt[1]
	} else if y != "" {
		name = nm(y)
	}
	acts := []Action{workshop(p, name)}
	if y != "" {
		// One step, in A's place (16 §4): two actions on space only ever enabled B, and with
		// B named like A the pair read "enable MendAndRecycle / disable MendAndRecycle".
		acts = []Action{{Kind: ActReplace, Key: "space", Label: Tf("Use %s instead", name), Refs: []string{TokRef(st, x)}, Undo: true,
			Done: T("Replaced with recommended mods")}}
	}
	// The player may keep another version on purpose (an unofficial port for a newer game).
	acts = append(acts, ignoreIt(p, nm(x)))
	b.add(Need{rank: 5, Group: GroupList, Text: Tf("%s has a maintained replacement: %s", nm(x), name), Actions: acts, Counted: true, Mods: c.ids, Status: c.s,
		Title: Tf("%s has a maintained replacement", nm(x)), Why: Tf("%s is no longer maintained. %s does the same and is maintained.", nm(x), name), Evidence: c.ev})
}

// depMissing is a missing dependency's item, unless a missing list entry covers it.
func (b *itemBuilder) depMissing(c problemCtx) {
	st, p, x, y, nm := b.st, c.p, c.x, c.y, b.nm
	if b.inList[dependencyTarget(st, y)] {
		b.missingOwners[dependencyTarget(st, y)] = append(b.missingOwners[dependencyTarget(st, y)], owners(st, x)...)
		return // the missing-entry card covers the dependency as well
	}
	dep := depName(p.Claim, strings.TrimPrefix(y, "pkg:"))
	if dep == strings.TrimPrefix(y, "pkg:") {
		dep = nm(y)
	}
	if officialPkg(y) { // a DLC: not in the Workshop (audit, GitHub #59)
		b.add(Need{Group: GroupDeps, Target: dependencyTarget(st, y), RequiredBy: owners(st, x), Text: Tf("%s needs the %s DLC, which is not installed", nm(x), dep),
			Actions: []Action{disable(st, x, T("Disable")), ignoreDep(p)}, Counted: true, Mods: c.ids, Status: c.s,
			Title: Tf("Missing DLC: %s", dep), Why: Tf("%s needs it; DLCs come from Steam, not the Workshop.", nm(x)), Evidence: c.ev})
		return
	}
	b.add(Need{Group: GroupDeps, Target: dependencyTarget(st, y), RequiredBy: owners(st, x), Text: Tf("%s needs %s · %s is not installed", nm(x), dep, dep), Actions: b.depActions(p, workshop(p, dep), dependencyTarget(st, y), dep), Counted: true, Mods: c.ids, Status: c.s,
		Title: Tf("Missing dependency: %s", dep), Why: Tf("%s needs it, but it is not installed.", nm(x)), Evidence: c.ev})
}

// depObservedMissing is an undeclared dependency seen in shared logs.
func (b *itemBuilder) depObservedMissing(c problemCtx) {
	st, p, x, y, nm := b.st, c.p, c.x, c.y, b.nm
	if strings.HasPrefix(y, "pkg:") {
		dep := nm(y)
		first, why := workshop(p, dep), Tf("%s does not declare it, but in shared logs it fails without it. It is not installed.", nm(x))
		if officialPkg(y) { // a DLC comes from Steam, not the Workshop (audit, GitHub #59)
			first, why = disable(st, x, T("Disable")), Tf("%s does not declare it, but in shared logs it fails without that DLC. It is not installed.", nm(x))
		}
		if app.IsCosmetic(p.Finding) {
			why = Tf("%s does not declare it, but in shared logs its sounds or textures go missing without it. It is not installed.", nm(x))
		}
		b.add(Need{Group: GroupDeps, Target: dependencyTarget(st, y), RequiredBy: owners(st, x), Text: Tf("%s may need %s, which is not installed (seen in shared logs)", nm(x), dep), Actions: []Action{first, ignoreDep(p)}, Counted: true, Mods: c.ids, Status: c.s,
			Title: Tf("Probably missing: %s", dep), Why: why, Evidence: c.ev})
	} else {
		b.add(Need{Group: GroupDeps, Target: dependencyTarget(st, y), RequiredBy: owners(st, x), Text: Tf("%s may need %s, which is disabled (seen in shared logs)", nm(x), nm(y)), Actions: []Action{enable(st, y), ignoreDep(p)}, Counted: true, Mods: c.ids, Status: c.s,
			Title: Tf("Probably missing: %s", nm(y)), Why: Tf("%s does not declare it, but in shared logs it fails without it. It is not enabled.", nm(x)), Evidence: c.ev})
	}
}

// comboKnownBad is a pair, or a version, that shared logs show failing.
func (b *itemBuilder) comboKnownBad(c problemCtx) {
	st, x, y, nm := b.st, c.x, c.y, b.nm
	if y != "" {
		b.add(Need{Group: GroupConflict, Text: Tf("%s and %s often produce errors together (seen in shared logs)", nm(x), nm(y)), Actions: []Action{disableOne(st, b.dependents, x, y), ignoreIt(c.p, nm(x))}, Counted: true, Mods: c.ids, Status: c.s,
			Title: Tf("%s and %s often fail together", nm(x), nm(y)), Why: T("In shared logs, this pair errors far more often than either one alone. If errors appear, disable one."), Evidence: c.ev})
	} else {
		b.add(Need{Group: GroupConflict, Text: Tf("This version of %s often errors in shared logs; other versions did not", nm(x)), Actions: []Action{disable(st, x, Tf("Disable %s", nm(x))), ignoreIt(c.p, nm(x))}, Counted: true, Mods: c.ids, Status: c.s,
			Title: Tf("This version of %s often fails", nm(x)), Why: T("In shared logs, this version errors and other versions do not. Updating usually helps."), Evidence: c.ev})
	}
}

// incompatBridged: a declared incompatibility that a third enabled Mod names on both sides,
// which makes them work together (05 §4.3, issue #45): worth knowing, not counted. The
// item marks the pair's rows, not the bridge's.
func (b *itemBuilder) incompatBridged(c problemCtx) {
	nm := b.nm
	if len(c.subj) < 3 {
		return
	}
	bridge := c.subj[2]
	b.add(Need{Group: GroupConflict, Text: Tf("%s makes %s and %s work together", nm(bridge), nm(c.x), nm(c.y)),
		Actions: []Action{ignoreIt(c.p, nm(c.x))}, Counted: false, Mods: c.ids[:2], Status: StatusHint,
		Why:      Tf("One of them says they do not work together, but %s requires or loads after both: it exists to make them work together. Nothing to do.", nm(bridge)),
		Evidence: c.ev})
}

// patchNoMatch merges a patch whose target is not enabled, or keeps it for the quiet items.
func (b *itemBuilder) patchNoMatch(c problemCtx) {
	st, p, x, y, nm := b.st, c.p, c.x, c.y, b.nm
	if id := finding.InstID(y); id != "" && st.Position(id) > 0 {
		return
	}
	if y == "" {
		// no inactive target: the Mod does not fit what it changes; one quiet item per
		// Mod, after the loop (patchItems)
		if b.patchOther[x] == nil {
			b.patchOrder = append(b.patchOrder, x)
		}
		b.patchOther[x] = append(b.patchOther[x], p)
		return
	}
	text, why := Tf("%s: partly inactive · needs %s, which is disabled", nm(x), nm(y)), Tf("It changes things %s adds, but %s is disabled.", nm(y), nm(y))
	if hasReason(p, analyze.ReasonFolderInactive) {
		// what it changes loads only with that Mod (a conditional load folder), which need not
		// be the Mod that adds it (VM 2026-11-23: Reel Storage's defs, loaded with VE Props)
		text, why = Tf("%s: partly inactive without %s", nm(x), nm(y)), Tf("It changes things that load only when %s is enabled.", nm(y))
	}
	b.merge("patch|"+x+"|"+y, nm(x), nm(y), Need{Group: GroupDeps, Target: dependencyTarget(st, y), RequiredBy: owners(st, x), Text: text,
		Actions: []Action{enable(st, y), problemAction(p.Ref)}, Counted: true, Mods: c.ids, Status: c.s,
		Title: Tf("Part of %s does not take effect", nm(x)), Why: why, Evidence: c.ev})
}

// hasReason: a patch.no-match problem names this reason (analyze.Reason…).
func hasReason(p *app.Problem, r string) bool {
	for _, e := range p.Evidence {
		if e.Text == "reason "+r {
			return true
		}
	}
	return false
}

// textureStale is a mod changed since its textures were converted.
func (b *itemBuilder) textureStale(c problemCtx) {
	x, nm := c.x, b.nm
	ref := TokRef(b.st, x)
	b.add(Need{Group: GroupHidden, Text: Tf("%s changed since its textures were converted", nm(x)),
		Actions: []Action{
			{Kind: ActTextures, Key: "T", Label: T("Convert again"), Refs: []string{ref}, Confirm: T("Press T again to convert its textures again"),
				Warn: T("RimArcho writes the DDS again next to the PNGs that changed"), Done: Tf("Reconverted the textures of %s", nm(x))},
			{Kind: ActTexClean, Key: "C", Label: T("Remove the converted textures"), Refs: []string{ref}, Confirm: T("Press C again to delete RimArcho's DDS"),
				Warn: T("RimArcho's DDS are deleted. The PNGs stay and the game uses them again"), Done: Tf("Converted textures of %s removed", nm(x))},
		}, Counted: true, Mods: c.ids, Status: c.s,
		Title: Tf("%s changed since its textures were converted", nm(x)), Why: T("The game may show its old textures. Convert them again, or remove them"), Evidence: c.ev})
}

// modsDuplicate is the duplicate-copies item, its move-to-locked actions warned with their links.
func (b *itemBuilder) modsDuplicate(c problemCtx) {
	n := modsDuplicateNeed(b.st, c.p, c.ids)
	for i := range n.Actions {
		act := &n.Actions[i]
		if act.Kind == ActMoveLocked && len(act.Refs) > 0 {
			if r, err := b.a.MoveToLocked(act.Refs[0], true); err == nil {
				act.Warn += "\n" + strings.Join(Lines(r.Links.Lines()), "\n")
			} else {
				act.Warn += "\n" + err.Error()
			}
		}
	}
	b.add(n)
}

// patchItems adds the quiet patch items, folded when there are many.
func (b *itemBuilder) patchItems() {
	b.cur, b.linkProblem = "patch.no-match", nil
	var quiet, loud []Need
	for _, x := range b.patchOrder {
		if it := patchItem(b.st, x, b.nm(x), b.patchOther[x], b.logs[finding.InstID(x)]); it.Counted {
			loud = append(loud, it) // the log showed it
		} else {
			quiet = append(quiet, it)
		}
	}
	if len(loud) > 3 {
		// one counted item, not one per Mod: a long list of the same sentence says nothing
		b.add(foldPatchItems(loud))
	} else {
		for _, it := range loud {
			b.add(it)
		}
	}
	if len(quiet) > 3 {
		// many Mods (an old list on a new game): one folded item, each row keeps its reason
		b.add(foldPatchItems(quiet))
	} else {
		for _, it := range quiet {
			b.add(it)
		}
	}
}

// missingOwnersOf gives each missing entry the mods that need it.
func (b *itemBuilder) missingOwnersOf() {
	for _, entries := range [][]missingEntry{b.missing, b.installed, b.downloading} {
		for i := range entries {
			m := &entries[i]
			m.n.RequiredBy = b.missingOwners[dependencyTarget(b.st, "pkg:"+m.pkg)]
			for _, o := range m.n.RequiredBy {
				m.n.Mods = append(m.n.Mods, o.ID)
			}
			m.n.Fold = len(m.n.Mods) > 1
		}
	}
}

// foldEntries collects the entries' links, owners, mods and names into the folded item f.
func foldEntries(f *Need, entries []missingEntry) {
	for _, m := range entries {
		f.linkProblems = append(f.linkProblems, m.n.linkProblems...)
		f.RequiredBy = append(f.RequiredBy, m.n.RequiredBy...)
		f.Mods = append(f.Mods, m.n.Mods...)
		f.Parts = append(f.Parts, m.name)
	}
}

// installedItem is the one item for the entries an installed copy can stand in for.
func (b *itemBuilder) installedItem() {
	installed := b.installed
	if len(installed) == 0 {
		return
	}
	f := Need{rank: 4, Group: GroupList, Counted: true, Status: installed[0].n.Status, Fold: true, code: "entry.missing",
		Text:     Tf("%d mods in the list can use installed copies", len(installed)),
		Why:      T("Use the installed copies in the same positions. Needed links are created on save or launch."),
		Evidence: installed[0].n.Evidence}
	var packages []string
	foldEntries(&f, installed)
	for _, m := range installed {
		packages = append(packages, m.pkg)
	}
	f.Actions = []Action{
		{Kind: ActUseInstalled, Key: "space", Label: T("Use installed copies"), Refs: packages, Undo: true, Done: T("Using installed copies")},
		{Kind: ActFold, Key: "f", Label: T("Show which")},
	}
	f.refReasons = map[string]Reason{}
	for _, m := range installed {
		f.refReasons[m.ref] = missingRowReason(m.n, f.Actions[0])
	}
	b.add(f)
}

// downloadingItem is the item, folded for several, of the entries Steam is still downloading.
func (b *itemBuilder) downloadingItem() {
	downloading := b.downloading
	switch len(downloading) {
	case 0:
	case 1:
		n := downloading[0].n
		r := missingRowReason(n)
		r.Status = StatusWarn
		n.refReasons = map[string]Reason{downloading[0].ref: r}
		b.add(n)
	default:
		f := Need{rank: 4, Group: GroupList, Counted: true, Status: StatusWarn, Fold: true, code: "entry.missing",
			Text:     Tf("%d mods in the list are still downloading in Steam", len(downloading)),
			Why:      T("Subscribed in Steam, but their folders are not complete yet. RimArcho reads them once Steam is done."),
			Evidence: downloading[0].n.Evidence, Actions: []Action{{Kind: ActFold, Key: "f", Label: T("Show which")}}}
		f.refReasons = map[string]Reason{}
		foldEntries(&f, downloading)
		for _, m := range downloading {
			r := missingRowReason(m.n)
			r.Status = StatusWarn
			f.refReasons[m.ref] = r
		}
		b.add(f)
	}
}

// missingItem is the item, folded for several, of the entries that are not installed.
func (b *itemBuilder) missingItem() {
	missing := b.missing
	switch len(missing) {
	case 0:
	case 1:
		n := missing[0].n
		if ws := missing[0].ws; ws != "" {
			n.Actions = append([]Action{subscribeAction([]string{ws}, T("Subscribe"))}, n.Actions...)
		}
		n.refReasons = map[string]Reason{missing[0].ref: missingRowReason(n)}
		b.add(n)
	default:
		f := Need{rank: 4, Group: GroupList, Counted: true, Status: missing[0].n.Status, Fold: true, code: "entry.missing",
			Text:     Tf("%d mods in the list are not installed", len(missing)),
			Why:      T("In the list, but no mod folder has them. Once subscribed and downloaded, they take their place in the list."),
			Evidence: missing[0].n.Evidence}
		var ws, refs []string
		foldEntries(&f, missing)
		for _, m := range missing {
			refs = append(refs, TokRef(b.st, "pkg:"+m.pkg))
			if m.ws != "" {
				ws = append(ws, m.ws)
			}
		}
		if len(ws) > 0 {
			label := Tf("Subscribe to all %d", len(ws))
			if len(ws) < len(missing) {
				label = Tf("Subscribe to the %d on the Workshop", len(ws))
			}
			f.Actions = append(f.Actions, subscribeAction(ws, label))
		}
		removeAll := Action{Kind: ActDisable, Key: "x", Label: T("Remove them from the list"), Refs: refs, Done: Tf("%d mods removed from the list", len(refs))}
		f.Actions = append(f.Actions, removeAll, Action{Kind: ActFold, Key: "f", Label: T("Show which")})
		// Each row's icon offers its own fixes and removing every entry that is not
		// installed, so clearing a list after unsubscribing is one click from any row.
		removeAll.Label = Tf("Remove %d not installed", len(refs))
		f.refReasons = map[string]Reason{}
		for _, m := range missing {
			f.refReasons[m.ref] = missingRowReason(m.n, removeAll)
		}
		b.add(f)
	}
}

// mergedItems adds the merged items, worded for the number of problems each stands for.
func (b *itemBuilder) mergedItems() {
	for _, k := range b.mergeKeys {
		m := b.merges[k]
		n := m.n
		if c := len(m.srcs); c > 1 {
			if strings.HasPrefix(k, "def|") {
				n.Title = Tf("%d parts of %s may be missing a dependency", c, m.x)
				n.Text = Tf("%d parts of %s build on definitions no enabled mod provides. A dependency may be missing.", c, m.x)
				n.Why = T("They build on definitions no enabled mod provides.")
			} else {
				n.Title = Tf("%d patches of %s do not take effect", c, m.x)
				n.Text = Tf("%d patches of %s inactive · target %s is disabled", c, m.x, m.y)
				n.Why = Tf("They change things %s adds, but %s is disabled.", m.y, m.y)
				// what some change loads only with that Mod: say so, not that they target it (audit, GitHub #59)
				folder := 0
				for _, p := range n.linkProblems {
					if p != nil && hasReason(p, analyze.ReasonFolderInactive) {
						folder++
					}
				}
				switch {
				case folder == len(n.linkProblems):
					n.Text = Tf("%d patches of %s do not take effect without %s", c, m.x, m.y)
					n.Why = Tf("They change things that load only when %s is enabled.", m.y)
				case folder > 0:
					n.Text = Tf("%d patches of %s do not take effect without %s", c, m.x, m.y)
					n.Why = Tf("Some change things %s adds, others things that load only when %s is enabled.", m.y, m.y)
				}
			}
			n.Parts, n.Fold = m.srcs, true
			ev := *n.Evidence
			ev.Source = Tf("%s and %d more", m.srcs[0], c-1)
			n.Evidence = &ev
			n.Actions = append(append([]Action{}, n.Actions...), Action{Kind: ActFold, Key: "f", Label: T("Show which")})
		}
		b.add(n)
	}
}

// weakItem is the one dimmed item of the weak order preferences not met.
func (b *itemBuilder) weakItem() {
	// a pair the player made their rule is an order requirement now: its Mod's own weaker
	// loadAfter between the same two is not counted again here (GitHub #82)
	strong := map[string]bool{}
	for _, o := range b.order {
		for _, p := range o.linkProblems {
			strong[p.Key] = true
		}
	}
	b.weak = slices.DeleteFunc(b.weak, func(w Need) bool {
		return len(w.linkProblems) > 0 && strong[w.linkProblems[0].Key]
	})
	if len(b.weak) == 0 {
		return
	}
	// Weak and harmless constraints (08 §1.3): breaking them went with no more errors in
	// shared logs. One dimmed, uncounted item; sorting still puts them right.
	f := Need{rank: 8, Group: GroupList, Status: StatusWarn, Dim: true, Fold: true, code: "order.violated",
		Text:     Tf("%d weaker order preferences not met", len(b.weak)),
		Why:      T("loadAfter and community rules: breaking them caused no extra errors in shared logs. Sorting puts them right."),
		Evidence: cutoffChip(evidence(EvCorpus, T("Load-order constraint strength")), b.st.Ix.Known().Cutoff)}
	var keys []string
	for _, w := range b.weak {
		f.linkProblems = append(f.linkProblems, w.linkProblems...)
		f.Mods = append(f.Mods, w.Mods...)
		f.Parts = append(f.Parts, w.Text)
		for _, p := range w.linkProblems {
			if !slices.Contains(keys, p.Key) {
				keys = append(keys, p.Key)
			}
		}
	}
	// Details: each one, why it is weaker, and making it the player's rule (GitHub #82)
	f.Actions = []Action{weakRulesAction(keys), sortAction(), {Kind: ActFold, Key: "f", Label: T("Show which")}}
	b.add(f)
}

// orderItem is the order item, folded when several constraints are broken.
func (b *itemBuilder) orderItem() {
	order := b.order
	switch len(order) {
	case 0:
	case 1:
		b.add(order[0])
	default:
		f := Need{rank: 1, Group: GroupList, Counted: true, Status: StatusWarn, Fold: true, code: "order.violated"}
		seen := map[string]bool{}
		for _, o := range order {
			f.linkProblems = append(f.linkProblems, o.linkProblems...)
			f.Parts = append(f.Parts, o.Text)
			if len(o.Mods) > 0 && !seen[o.Mods[0]] {
				seen[o.Mods[0]] = true
				f.Mods = append(f.Mods, o.Mods[0])
			}
		}
		f.Text = Tf("%d mods are out of order", len(seen))
		f.Why = T("Sorting puts them right in one step. Show which to see each one.")
		f.Evidence = order[0].Evidence
		f.Actions = []Action{sortAction(), {Kind: ActFold, Key: "enter", Label: T("Show which")}}
		b.add(f)
	}
}

// versionItem is the one item of the mods that do not list the game as supported.
func (b *itemBuilder) versionItem() {
	versions, st := b.versions, b.st
	n := len(versions)
	warn := 0
	for _, v := range versions {
		if v.Severity == finding.Warning {
			warn++
		}
	}
	confirmed := len(b.ps.Confirmed)
	if warn == 0 {
		// Every warning is confirmed (or only older versions are left, which stay quiet):
		// nothing breaks the game; one quiet line under worth knowing, no button (05 §4.2).
		if confirmed > 0 {
			b.add(confirmedVersionsNeed(st, b.ps.Confirmed))
		}
		return
	}
	mm := st.GameMM()
	text := Tf("%d mods do not list %s as supported", n, mm)
	if prev := app.PrevMinor(mm); prev != "" {
		text = Tf("%d mods do not list %s as supported (%d of them list %s)", n, mm, warn, prev)
	}
	versionMods := make([]string, 0, n)
	reasons := make(map[string]Reason, n)
	reasonOf := versionReasonBuilder(mm, false)
	for _, v := range versions {
		id := v.SubjectInstance()
		versionMods = append(versionMods, id)
		reasons[id] = reasonOf(st.Ix.ByID[id])
	}
	var also []string
	if confirmed > 0 {
		// what community data answers is not a problem: a muted line, the list's last group
		also = []string{confirmedMoreText(confirmed)}
	}
	b.add(Need{rank: 5, Group: GroupList, Text: text, Counted: true, Status: StatusWarn, Mods: versionMods, Fold: true,
		code: "version.unsupported", rowReasons: reasons, Also: also,
		Why: Tf("They may still work; their authors have not marked %s.", mm), Evidence: evidence(EvDeclared, T("About.xml supportedVersions")),
		Actions: []Action{{Kind: ActVersionList, Key: "enter", Label: T("See the list"), Title: Tf("Does not list %s as supported", mm), GameVersion: mm}, versionBatch(st, versions, false)}})
}

// lastRunItems adds the current log's errors, one item per mod (16 §2.4), and the earlier logs.
func (b *itemBuilder) lastRunItems() {
	st, ix, nm := b.st, b.st.Ix, b.nm
	logWhen := ""
	for _, r := range b.ps.Logs {
		if !r.Stale() && !r.ModTime.IsZero() {
			logWhen = ShortDate(r.ModTime) + " " + r.ModTime.In(b.a.Loc).Format("15:04")
			break
		}
	}
	var subjectsOrder []string
	for id := range b.logs {
		subjectsOrder = append(subjectsOrder, id)
	}
	sort.Slice(subjectsOrder, func(i, j int) bool { return nm(finding.Inst(subjectsOrder[i])) < nm(finding.Inst(subjectsOrder[j])) })
	for _, id := range subjectsOrder {
		argv := []string{"problems", "--code", "log"}
		var ids []string
		name := T("Unknown source")
		if id != "" {
			argv = append(argv, "--subject", ix.Ref(id))
			ids = []string{id}
			name = nm(finding.Inst(id))
		}
		for _, n := range lastRunNeeds(name, b.logs[id], logWhen, id != "") {
			// a save or mod used its content but it is not in the list (missing references)
			if id != "" && st.Position(id) == 0 {
				n.Why += T("; it is not in the list")
				n.Text = n.Title + T(": ") + Fragment(n.Why)
			}
			n.Mods = ids
			n.Actions[0].Argv = argv
			b.add(n)
		}
	}
	for _, r := range b.ps.Logs {
		if r.Stale() {
			b.add(Need{Group: GroupLastRun, Text: Tf("Earlier log  %s  %s", ShortDate(r.ModTime), r.MM), Dim: true,
				Actions: []Action{{Kind: ActGameLog, Key: "enter", Label: T("Open game log"), LogPath: r.Path, Argv: []string{"log", "--file", r.Path}}}})
		}
	}
}

// goneQuestion: an identity question about two copies that are both removed from disk and
// neither in this list. Its answer changes nothing this list loads, so Can it run leaves it
// out (it stays in archo identity list); it counted as a warning on every list (1.1.11 V1).
func goneQuestion(st *app.LoadoutState, q *store.Question) bool {
	for _, id := range []string{q.InstanceID, q.CandidateID} {
		if m := st.Ix.ByID[id]; m != nil && m.Status == identity.Live || st.Position(id) > 0 {
			return false
		}
	}
	return true
}

// confirmItems adds what needs the player's answer: identity questions, outside changes of
// the list, dropped mods and a game version the list does not allow.
func (b *itemBuilder) confirmItems() {
	a, st := b.a, b.st
	if qs, err := a.Store.Questions(st.Ix.Env.GameID, false); err == nil {
		for _, q := range qs {
			if goneQuestion(st, q) {
				continue
			}
			b.out = append(b.out, questionNeed(st, q))
		}
	}
	if v := st.WS.Conflict; v != 0 {
		b.add(Need{Group: GroupConfirm, Text: T("ModsConfig.xml was changed outside RimArcho"), Counted: true, Status: StatusWarn,
			Why: T("This list was also changed afterwards. Use the outside change, or keep the current one."), Evidence: evidence(EvInferred, T("ModsConfig.xml differs from what RimArcho wrote")), Actions: []Action{
				viewAction(T("See the difference"), "loadout", "diff", fmt.Sprintf("v%d", v), "workspace"),
				// One step: u brings the list back (16 §6), so no confirmation.
				{Kind: ActLoadExternal, Key: "L", Label: T("Use the outside change"), Version: v, Undo: true,
					Done: T("Outside change in use")},
				{Kind: ActDismissConflict, Key: "I", Label: T("Ignore"), Done: T("Outside change ignored · kept in the history")},
			}})
	}
	for _, n := range resetNeeds(a, st) {
		b.add(n)
	}
	if n := droppedNeed(a, st); n != nil {
		b.add(*n)
	}
	b.planVersionItem()
	b.otherConflictItems()
}

// planVersionItem: the game now is not among the versions the list allows (07 §1.6),
// something to confirm, not a block; version.unsupported still checks each mod against the game.
func (b *itemBuilder) planVersionItem() {
	st := b.st
	pv, err := b.a.PlanVersionsOf(st, st.Plan)
	if err != nil || pv.Game == "" || len(pv.Allowed) == 0 || slices.Contains(pv.Allowed, pv.Game) {
		return
	}
	name, allowed := st.Plan.Name, app.FormatVersions(pv.Allowed)
	b.add(Need{Group: GroupConfirm, Counted: true, Status: StatusWarn, DismissKey: strings.Join(pv.Allowed, ","),
		Text:     Tf("%s allows %s · the game is %s", name, allowed, pv.Game),
		Title:    Tf("%s allows %s · the game is %s", name, allowed, pv.Game),
		Why:      T("The list names the game versions it is for. Add this one to play it here. Launching is not blocked."),
		Evidence: evidence(EvInferred, T("Game versions")),
		Actions: []Action{
			{Kind: ActAddVersion, Key: "V", Label: Tf("Add %s", pv.Game), Refs: []string{name, pv.Game}},
			{Kind: ActManageLists, Key: "M", Label: T("Go to list management"), Argv: []string{"plan", "versions", name}},
		}})
}

// otherConflictItems: other plans of the environment with an unloaded outside change
// (07 §4.3), resolved after switching to them.
func (b *itemBuilder) otherConflictItems() {
	cs, err := b.a.Conflicts(b.st)
	if err != nil {
		return
	}
	for _, c := range cs {
		if !c.Current {
			// It does not stop this list's launch (07 §4.1): settled here, without switching.
			b.add(Need{Group: GroupConfirm, Text: Tf("ModsConfig.xml was changed outside RimArcho · list %s keeps it as v%d, not used yet", c.Plan.Name, c.Version),
				Why:     Tf("the change was made to %s, the list the game had; launching this list is not stopped. Switch to %s to use it, or ignore it.", c.Plan.Name, c.Plan.Name),
				Counted: true, Status: StatusWarn, Actions: []Action{
					{Kind: ActDismissConflict, Key: "I", Label: T("Ignore"), Refs: []string{c.Plan.Name}, Done: T("Outside change ignored · kept in the history")},
					{Kind: ActManageLists, Key: "M", Label: T("Go to list management"), Argv: []string{"plan", "list"}},
				}})
		}
	}
}

// officialPkg: a token naming Core or a DLC, which Steam installs with the game, never the
// Workshop.
func officialPkg(tok string) bool {
	p := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(tok, "pkg:"), "_steam"))
	return p == "ludeon.rimworld" || strings.HasPrefix(p, "ludeon.rimworld.")
}

// dlcName is a DLC's name from its packageId: ludeon.rimworld.royalty → Royalty.
func dlcName(pkg string) string {
	last := pkg[strings.LastIndex(pkg, ".")+1:]
	if last == "" {
		return pkg
	}
	return strings.ToUpper(last[:1]) + last[1:]
}

// samePackageItem is the item for an enabled Mod the game skips because another installed
// Mod with the same package id wins (07 §2.1, 05 §4.3): the list names the package id, so
// the game loads the winner and "Disable" would disable both. The two are different Mods
// (often a maintained replacement that kept the original's package id), not copies of one
// lineage, and usually share a name: each is named with its Workshop ID or source, and the
// text says which one loads and which one does not.
//
// Two copies of one lineage (a Mod copied into a second Mods/ folder) are one Mod: the item
// then says which folder's copy the game loads (copiesItem).
func (b *itemBuilder) samePackageItem(c problemCtx, enabled, winner *store.Mod) {
	st := b.st
	if enabled.LineageID != "" && enabled.LineageID == winner.LineageID {
		b.copiesItem(c, enabled, winner)
		return
	}
	// the bold line says the two differ, the small line which is which (the user's wording, 2026-12-10)
	text := Tf("The %s in the list and the %s the game loads are not the same mod", enabled.DisplayName(), winner.DisplayName())
	why := Tf("The game loads %s, not %s. These two Mods use the same package id (%s).", ModDesc(winner), ModDesc(enabled), enabled.PackageID)
	var acts []Action
	if winner.WorkshopID() != "" && winner.Kind == source.Workshop {
		acts = append(acts, unsubscribeMod(st, winner, enabled))
	}
	acts = append(acts, Action{Kind: ActSwap, Key: "space", Label: Tf("Use %s in the list", ModWhere(winner)), Refs: []string{st.Ix.Ref(enabled.ID), st.Ix.Ref(winner.ID)}, Undo: true,
		Done: Tf("The list now uses %s (unsaved)", ModDesc(winner))})
	b.add(Need{rank: 4, Group: GroupList, Text: text, Actions: acts, Counted: true, Mods: c.ids, Status: c.s, Title: text, Why: why, Evidence: c.ev})
}

// copiesItem: the list holds a copy of a Mod the game skips because another copy of the
// same Mod, with the same package id, loads instead (07 §2.1). Disabling it disables both;
// the fix is to use the copy that loads, named by its folder.
func (b *itemBuilder) copiesItem(c problemCtx, enabled, winner *store.Mod) {
	st := b.st
	at, skipped := CopyFolder(st, winner), CopyFolder(st, enabled)
	text := Tf("The game loads %s from %s, not the copy in the list", winner.DisplayName(), at)
	why := Tf("%s and %s hold copies of the same mod with one package id (%s). The game loads the one in %s and skips the one in the list.", at, skipped, enabled.PackageID, at)
	acts := []Action{{Kind: ActSwap, Key: "space", Label: Tf("Use the copy in %s", at), Refs: []string{st.Ix.Ref(enabled.ID), st.Ix.Ref(winner.ID)}, Undo: true,
		Done: Tf("The list now uses the copy in %s (unsaved)", at)}}
	b.add(Need{rank: 4, Group: GroupList, Text: text, Actions: acts, Counted: true, Mods: c.ids, Status: c.s, Title: text, Why: why, Evidence: c.ev})
}

// CopyFolder names the folder a copy of a Mod is in, as a player finds it: "Workshop <id>"
// for a Workshop copy, else the game's Mods folder it is seen under (Mods\VMSlowPatch on
// Windows), else its source and folder.
func CopyFolder(st *app.LoadoutState, m *store.Mod) string {
	if id := m.WorkshopID(); id != "" && m.Kind == source.Workshop {
		return Tf("Workshop %s", id)
	}
	if f := st.Reg.Folder(m.ID); f != "" && m.Kind == source.Local {
		return filepath.Join("Mods", f)
	}
	return m.SourceLabel + " " + m.Rel
}

// ModWhere names where a Mod comes from, short: its Workshop ID, else its source.
func ModWhere(m *store.Mod) string {
	if id := m.WorkshopID(); id != "" {
		return Tf("Workshop %s", id)
	}
	return m.SourceLabel
}

// ModDesc tells a Mod from another of the same name: where it comes from (ModWhere) and the
// game versions it supports.
func ModDesc(m *store.Mod) string {
	if v := strings.Fields(m.SupportedVersions); len(v) > 0 {
		return Tf("%s (%s, for %s)", m.DisplayName(), ModWhere(m), strings.Join(v, ", "))
	}
	return Tf("%s (%s)", m.DisplayName(), ModWhere(m))
}

// unsubscribeMod unsubscribes from the Workshop Mod m that wins over enabled, through the
// Steam client (confirm first: Steam deletes its folder).
func unsubscribeMod(st *app.LoadoutState, m, enabled *store.Mod) Action {
	return Action{Kind: ActUnsubscribe, Key: "U", Label: Tf("Unsubscribe from %s", ModWhere(m)), Refs: []string{st.Ix.Ref(m.ID)},
		Confirm: Tf("Press U again to unsubscribe from %s", ModWhere(m)), Warn: Tf("RimArcho asks Steam to unsubscribe from %s. Steam then deletes its folder.", ModDesc(m)),
		Done: Tf("Unsubscribed from %s; the game loads %s after the next scan", ModWhere(m), ModWhere(enabled))}
}

// weakRulesAction opens the weaker order preferences keys names one by one (WeakRules).
func weakRulesAction(keys []string) Action {
	return Action{Kind: ActWeakRules, Key: "enter", Label: T("Details"), Tip: T("Each one, why it is weaker, and make it your rule"), Refs: keys}
}
