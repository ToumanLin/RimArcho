package view

import (
	"slices"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// How Can it run lays its items out (16 §2.4, §5): what merges into the sort item, what the
// two columns say about each other, and what other pages handle.

// mergeIntoSort: weak order preferences and order cycles are what sorting settles anyway.
// With a counted item that sorts (S) they are lines of that item (Also), the cycle's
// list of requirements one of its actions, and they are shown inside it (Into). Without
// one they are hints of their own. Call after identifyNeed: Into is the host's ID.
func mergeIntoSort(items []Need) {
	host := slices.IndexFunc(items, func(it Need) bool {
		return it.Counted && it.Section <= SectionBefore && slices.ContainsFunc(it.Actions, func(a Action) bool { return a.Kind == ActSort })
	})
	for i := range items {
		it := &items[i]
		if i == host || it.Group != GroupList {
			continue
		}
		weak := it.code == "order.violated" && !it.Counted
		cycle := it.code == "order.cycle"
		if !weak && !cycle {
			continue
		}
		if host < 0 {
			it.Section = SectionHint
			continue
		}
		h := &items[host]
		if weak {
			h.Also = append(h.Also, Tf("also meets %d weaker order preferences", len(it.Parts)))
		} else {
			h.Also = append(h.Also, Tf("the cycle of %d mods is settled by priority; %s", len(it.Mods), it.Why))
			for _, a := range it.Actions {
				if a.Kind == ActList {
					a.Key = "v"
					a.Label = T("see the cycle")
					h.Actions = append(h.Actions, a)
				}
			}
		}
		it.Into = h.ID
	}
	if host >= 0 && len(items[host].Also) > 0 {
		identifyNeed(&items[host]) // the actions it took over get their ids
	}
}

// relateNeeds links the last run's error groups with the left column's items about the
// same mod: a dependency it needs (dep.*'s RequiredBy) or a shared-log hint about it.
func relateNeeds(items []Need) {
	for i := range items {
		lg := &items[i]
		if lg.Group != GroupLastRun || len(lg.Mods) == 0 || lg.Dim {
			continue
		}
		subj := lg.Mods[0]
		for j := range items {
			o := &items[j]
			if !needAbout(o, subj) {
				continue
			}
			o.Related = append(o.Related, Related{ID: lg.ID, Text: Tf("in the last run: %s", needLine(*lg))})
			o.RunErrors += lg.Errors
			lg.Related = append(lg.Related, Related{ID: o.ID, Text: Tf("related: %s", needLine(*o))})
		}
	}
}

// RunSummary is the last run on Can it run (16 §2.4): how many errors, and the Mods that
// logged the most. Each Mod opens the game log at its first cluster.
type RunSummary struct {
	Errors int      `json:"errors"`
	Mods   []RunMod `json:"mods,omitempty"`
	More   int      `json:"more,omitempty"` // Mods with errors beyond Mods
}

// RunMod is one Mod of the last run: its errors over every phase of the run.
type RunMod struct {
	Name   string  `json:"name"`
	ID     string  `json:"id,omitempty"` // instance id; "" for errors without a source
	Errors int     `json:"errors"`
	Action *Action `json:"action,omitempty"`
}

// runSummaryMods is how many Mods the last-run block names.
const runSummaryMods = 4

// runSummary adds up the last run's counted error groups by Mod, most errors first.
func runSummary(items []Need, name func(id string) string) *RunSummary {
	out := &RunSummary{}
	at := map[string]int{}
	for i := range items {
		it := &items[i]
		if it.Group != GroupLastRun || !it.Counted || it.Dim || it.Errors == 0 {
			continue
		}
		id := ""
		if len(it.Mods) > 0 {
			id = it.Mods[0]
		}
		out.Errors += it.Errors
		j, ok := at[id]
		if !ok {
			j = len(out.Mods)
			at[id] = j
			m := RunMod{ID: id, Name: T("unknown source")}
			if id != "" {
				m.Name = name(id)
			}
			if len(it.Actions) > 0 {
				act := it.Actions[0]
				m.Action = &act
			}
			out.Mods = append(out.Mods, m)
		}
		out.Mods[j].Errors += it.Errors
	}
	sort.SliceStable(out.Mods, func(i, j int) bool { return out.Mods[i].Errors > out.Mods[j].Errors })
	if len(out.Mods) > runSummaryMods {
		out.More = len(out.Mods) - runSummaryMods
		out.Mods = out.Mods[:runSummaryMods]
	}
	return out
}

// needAbout: o is a left-column item about the Mod subj: a dependency subj needs (dep.*'s
// RequiredBy) or a shared-log hint about it. Items merged into another are not.
func needAbout(o *Need, subj string) bool {
	if o.Into != "" {
		return false
	}
	switch o.Section {
	case SectionStart, SectionBefore:
		return strings.HasPrefix(o.code, "dep.") && slices.ContainsFunc(o.RequiredBy, func(r ModOwner) bool { return r.ID == subj })
	case SectionHint:
		return slices.Contains(o.Mods, subj)
	}
	return false
}

func needLine(n Need) string {
	if n.Title != "" {
		return n.Title
	}
	return n.Text
}

// elsewhere counts what another page handles (SectionElsewhere): hidden and locked mods
// in Mod library (searched by their states), out-of-date converted textures in Texture optimisation.
func elsewhere(items []Need) []Elsewhere {
	lib, tex := 0, 0
	for _, it := range items {
		if it.Section != SectionElsewhere {
			continue
		}
		if it.code == "texture.stale" {
			tex++
		} else {
			lib++
		}
	}
	var out []Elsewhere
	if lib > 0 {
		out = append(out, Elsewhere{Page: "library", Count: lib, Text: Tf("%d hidden or locked mods are in the Mod library", lib), Query: "state:hidden state:residue state:updated"})
	}
	if tex > 0 {
		out = append(out, Elsewhere{Page: "textures", Count: tex, Text: Tf("%d mods' converted textures are out of date", tex)})
	}
	return out
}

// currentLinksFirst puts the current game's link group first (16 §2.4: the others fold
// into one line); the repair still covers every game.
func currentLinksFirst(items []Need, gameRoot string) {
	key := env.PathKey(realViewPath(gameRoot))
	order := func(gs []LinkGroup) {
		for i := range gs {
			gs[i].Current = env.PathKey(gs[i].Path) == key
		}
		sort.SliceStable(gs, func(i, j int) bool { return gs[i].Current && !gs[j].Current })
	}
	for i := range items {
		order(items[i].LinkGroups)
		for j := range items[i].Actions {
			order(items[i].Actions[j].LinkGroups)
		}
	}
}

// NeedsLead is Can it run's lead sentence (16 §2.4): the open list's verdict from the
// counted items before the start (sections 1–3) and of the runs (the last section), and
// whether the files were never checked or only suggestions are left. GUI screens.js
// needsLead writes the same.
func NeedsLead(plan string, before, runs int, never, suggestions bool) string {
	if plan == "" {
		plan = T("the list")
	}
	switch {
	case before > 0:
		return Tf("%s is not safe to play yet: %d to handle before you start, %d error groups in the last run", plan, before, runs)
	case runs > 0:
		return Tf("%s: %d error groups in the last run", plan, runs)
	case never:
		return Tf("%s: the mods' files are not checked yet.", plan)
	case suggestions:
		return Tf("%s can run; suggestions below may help if you see errors.", plan)
	}
	return Tf("%s can run: nothing to handle.", plan)
}

// AutoFixCount is how many items fix automatically (F) resolves: required mods that are installed but
// not enabled (CompleteDependencies enables them), and the sort it runs after (16 §5).
// 0: there is nothing it can fix, and the action is not offered.
func AutoFixCount(items []Need) int {
	enable, sorts := 0, 0
	for _, it := range items {
		if !it.Counted || it.Into != "" {
			continue
		}
		for _, a := range it.Actions {
			switch {
			case a.Kind == ActEnable && it.Target != "":
				enable++
			case a.Kind == ActSort:
				sorts++
			}
		}
	}
	if enable == 0 {
		return 0
	}
	return enable + sorts
}
