package view

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
)

// ProblemPanel is the small decision view; the full Mod card remains archo mod.
type ProblemPanel struct {
	Title     string   `json:"title"`
	Meaning   string   `json:"meaning"`
	Notes     []string `json:"notes,omitempty"`
	Affected  []string `json:"affected,omitempty"`
	Evidence  []string `json:"evidence,omitempty"`
	Actions   []Action `json:"actions"`
	Locations []string `json:"locations,omitempty"`
	Searching bool     `json:"searching,omitempty"`
	Primary   bool     `json:"primary,omitempty"`
}

func problemAction(ref string) Action {
	return Action{Kind: ActProblem, Key: "enter", Label: T("Details"), Tip: T("See the problem and fixes"), Problem: ref, Argv: []string{"problems", "--ref", ref}}
}

func parentType(typ string) string {
	typ = strings.TrimPrefix(typ, "Verse.")
	switch typ {
	case "HediffDef":
		return T("health condition")
	case "PawnKindDef":
		return T("pawn kind")
	case "ThingDef":
		return T("item, building or creature")
	case "RecipeDef":
		return T("recipe")
	case "GeneDef":
		return T("gene")
	case "ResearchProjectDef":
		return T("research project")
	default:
		return T("content")
	}
}
func parentPart(part app.ParentPart) string {
	name := part.Name
	if name == "" {
		name = T("unnamed content")
	}
	return Tf("%s %s cannot load: missing base content %s", parentType(part.Type), name, part.Parent)
}
func parentSummary(parts []app.ParentPart) string {
	var order []string
	counts := map[string]int{}
	for _, p := range parts {
		typ := parentType(p.Type)
		if counts[typ] == 0 {
			order = append(order, typ)
		}
		counts[typ]++
	}
	var out []string
	for _, typ := range order {
		out = append(out, Tf("%d × %s", counts[typ], typ))
	}
	return strings.Join(out, T("; "))
}

const parentRisk = "In shared logs, mods with missing base content were error sources in 16% of logs (4.1% by chance)"
const parentNext = "Enable a provider if one is found, or check the mod's Workshop requirements"
const parentCandidates = "Declared candidates may be optional companions only"
const parentRowWhy = "Their base content is missing; in shared logs these mods caused errors in 16% of logs (4.1% by chance)"

func parentNeed(st *app.LoadoutState, qs []*app.Problem, p *app.Problem) Need {
	var parts []app.ParentPart
	var lines []string
	for _, q := range qs {
		if part, ok := app.MissingParent(q); ok {
			parts = append(parts, part)
			lines = append(lines, parentPart(part))
		}
	}
	title := Tf("%s: %d added things cannot load", TokName(st, finding.Inst(p.SubjectInstance())), len(parts))
	n := Need{Group: GroupDeps, Text: title, Title: title, Why: T(parentRowWhy),
		Actions: []Action{problemAction(p.Ref)}, Counted: true, Mods: []string{p.SubjectInstance()}, Status: StatusErr}
	if len(lines) > 1 {
		n.Parts = lines
		n.Fold = true
		n.Actions = append(n.Actions, Action{Kind: ActFold, Key: "f", Label: T("Show which")})
	}
	return n
}

func BuildProblemPanel(a *app.App, ps *app.ProblemSet, ref string) (*ProblemPanel, error) {
	return buildProblemPanel(context.Background(), false, a, ps, ref)
}

// BuildProblemPanelContext also searches installed providers on the caller's request.
func BuildProblemPanelContext(ctx context.Context, a *app.App, ps *app.ProblemSet, ref string) (*ProblemPanel, error) {
	return buildProblemPanel(ctx, true, a, ps, ref)
}

// search asks for installed providers beyond the cache.
func buildProblemPanel(ctx context.Context, search bool, a *app.App, ps *app.ProblemSet, ref string) (*ProblemPanel, error) {
	var p *app.Problem
	for _, q := range ps.All() {
		if q.Ref == ref {
			p = q
			break
		}
	}
	if p == nil {
		return nil, &app.RefError{Ref: ref, Hint: "the current problems and their p: refs: archo problems"}
	}
	st := ps.State
	panel := &ProblemPanel{Title: Humanize(st, finding.Expand(p.Claim, st.Ix.Ref))}
	if p.Code == "def.parent-missing" {
		var h *app.ParentHelp
		var err error
		if !search {
			h, err = a.ParentHelp(ps, p)
		} else {
			h, err = a.FindParentHelp(ctx, ps, p)
		}
		if err != nil {
			return nil, err
		}
		parentPanel(panel, st, h, p, search)
		return panel, nil
	}
	// Reuse each item's existing explanation and fixes, leaving its wording owned by
	// the need table. No mod card or all-patches dump is used for problem inspection.
	for _, n := range BuildNeeds(a, st, ps).Items {
		for _, act := range n.Actions {
			if act.Kind == ActProblem && act.Problem == ref {
				if n.Title != "" {
					panel.Title = n.Title
				} else {
					panel.Title = n.Text
				}
				panel.Meaning = n.Why
				for _, fix := range n.Actions {
					if fix.Kind != ActProblem && fix.Kind != ActFold {
						panel.Actions = append(panel.Actions, fix)
					}
				}
			}
		}
	}
	problemEvidence(panel, st, ps, p)
	if m := st.Ix.ByID[p.SubjectInstance()]; m != nil {
		ws := m.WorkshopID()
		if ws == "" {
			if w, ok := a.WorkshopFor(m.PackageID); ok {
				ws = w.WorkshopID
			}
		}
		u := WorkshopSearch(m.DisplayName())
		if ws != "" {
			u = "https://steamcommunity.com/sharedfiles/filedetails/?id=" + ws
		}
		panel.Actions = append(panel.Actions, Action{Kind: ActOpenURL, Key: "o", Label: T("Open this mod's Workshop page"), URL: u, Done: T("Opened the Workshop page")})
	}
	if n := len(panel.Actions); p.Code == "def.refs-missing" && n > 1 && panel.Actions[0].Kind == ActDisable && panel.Actions[n-1].Kind == ActOpenURL {
		// the first button has the focus: looking for an update, not disabling
		panel.Actions = append([]Action{panel.Actions[n-1]}, panel.Actions[:n-1]...)
	}
	panel.Primary = len(panel.Actions) > 0 && (panel.Actions[0].Kind == ActEnable || panel.Actions[0].Kind == ActSubscribe)
	return panel, nil
}

// problemEvidence adds what a problem other than a missing parent rests on.
func problemEvidence(panel *ProblemPanel, st *app.LoadoutState, ps *app.ProblemSet, p *app.Problem) {
	if p.Code == "mod.known-error" {
		panel.Evidence = append(panel.Evidence, corpusEvidence(p).Source)
	} else if p.Code == "patch.no-match" {
		for _, q := range ps.List {
			if q.Code == p.Code && strings.Join(q.Subjects, "|") == strings.Join(p.Subjects, "|") {
				location := strings.SplitN(q.Claim, " ", 2)[0]
				panel.Affected = appendUnique(panel.Affected, Tf("Changes in %s don't take effect", location))
			}
		}
		panel.Evidence = append(panel.Evidence, evidenceFor(p).Source)
	} else if p.Code == "def.refs-missing" {
		refsPanel(panel, st, p)
	} else {
		for _, ev := range p.Evidence {
			panel.Evidence = appendUnique(panel.Evidence, Humanize(st, finding.Expand(ev.Text, st.Ix.Ref)))
		}
	}
}

// refLine reads the evidence of def.refs-missing (analyze.BrokenRef.text): where, what, why
// the whole definition is lost or where it is used, and the Mod that has it.
var refLine = regexp.MustCompile(`^(.+?:\d+): (?:class (\S+)|field (\S+) of (\S+)|(\S+ .+?)) is not there(?: \([^)]*\))?(?:, so (.+) does not load|: (.+?)(?:, [^,;]+)?)(?:; (\S+) \(not enabled\) has it)?$`)

// refsPanel lists what a Mod's XML names that is not there, each with its file.
func refsPanel(panel *ProblemPanel, st *app.LoadoutState, p *app.Problem) {
	for _, ev := range p.Evidence {
		m := refLine.FindStringSubmatch(ev.Text)
		if m == nil { // "+N more"
			panel.Affected, panel.Locations = append(panel.Affected, ev.Text), append(panel.Locations, "")
			continue
		}
		what := m[5]
		switch {
		case m[2] != "":
			what = Tf("C# class %s", m[2])
		case m[3] != "":
			what = Tf("field %s of %s", m[3], m[4])
		}
		line := Tf("%s, used by %s", what, m[7])
		if m[6] != "" {
			line = Tf("%s, so %s does not load", what, m[6])
		}
		panel.Affected, panel.Locations = append(panel.Affected, line), append(panel.Locations, m[1])
		if m[8] != "" { // the row's own sentence names one of these Mods
			if has := Tf("%s has some of them, but is not enabled.", TokName(st, m[8])); has != panel.Meaning {
				panel.Evidence = appendUnique(panel.Evidence, has)
			}
		}
	}
}

// parentPanel fills the panel of a definition whose parent is missing from its help.
func parentPanel(panel *ProblemPanel, st *app.LoadoutState, h *app.ParentHelp, p *app.Problem, search bool) {
	n := parentNeed(st, h.Problems, p)
	panel.Title = n.Title
	panel.Meaning = parentSummary(h.Parts)
	panel.Notes = []string{T(parentRisk)}
	unresolved := len(h.UnresolvedNames()) > 0
	switch {
	case !unresolved: // the enable buttons say what to do
	case h.SearchIncomplete:
		panel.Notes = append(panel.Notes, T("Not every installed mod could be checked"))
	case search && !h.CacheIncomplete:
		panel.Notes = append(panel.Notes, T("No installed mod supplies this base content, enabled or not"))
	default:
		panel.Notes = append(panel.Notes, T(parentNext))
	}
	panel.Searching = !search && unresolved
	for _, q := range h.Problems {
		if part, ok := app.MissingParent(q); ok {
			panel.Affected = append(panel.Affected, parentPart(part))
			locations, other := app.ParentLocations(q)
			panel.Locations = append(panel.Locations, strings.Join(locations, ", "))
			for _, ev := range other {
				panel.Evidence = appendUnique(panel.Evidence, Humanize(st, finding.Expand(ev, st.Ix.Ref)))
			}
		}
	}
	if parentFixes(panel, h) {
		panel.Notes = append(panel.Notes, T(parentCandidates))
	}
	if len(panel.Actions) > 0 && (panel.Actions[0].Kind == ActEnable || panel.Actions[0].Kind == ActSubscribe) {
		panel.Primary = true
	}
	if h.Quiet {
		panel.Notes = append(panel.Notes, T("The last run of this list had no errors from this mod. This is probably harmless content meant for an optional mod."))
		var refs []string
		for _, q := range h.Problems {
			if !q.Ignored {
				refs = append(refs, q.Ref)
			}
		}
		if len(refs) > 0 {
			panel.Actions = append(panel.Actions, Action{Kind: ActIgnore, Key: "I", Label: T("Ignore"), Tip: T("Do not warn about this again"), Refs: refs, Done: T("Ignored until the mod changes")})
		}
	}
}

// parentFixes adds the help's fixes as numbered actions; it reports whether any is a
// candidate to check rather than a mod already installed.
func parentFixes(panel *ProblemPanel, h *app.ParentHelp) (hasCandidates bool) {
	enabled := map[string]bool{}
	for _, fix := range h.Fixes {
		switch fix.Kind {
		case "enable":
			act := Action{Kind: ActEnable, Label: Tf("Enable %s", fix.Name), Refs: []string{fix.Ref}, Done: Tf("enabled %s", fix.Name), Undo: true}
			act.Key = fmt.Sprint(len(panel.Actions) + 1)
			if !enabled[fix.Ref] {
				panel.Actions = append(panel.Actions, act)
				enabled[fix.Ref] = true
			}
			panel.Evidence = appendUnique(panel.Evidence, Tf("%s supplies the missing base content %s (file check)", fix.Name, fix.Parent))
		case "subscribe", "search":
			hasCandidates = true
			label := Tf("Check candidate %s", fix.Name)
			var act Action
			if fix.Kind == "subscribe" {
				act = subscribeAction([]string{fix.Ref}, Tf("Subscribe to candidate %s", fix.Name))
				act.URL = fix.URL
			} else {
				act = Action{Kind: ActOpenURL, Label: label, URL: WorkshopSearch(fix.Name), Done: T("Opened the Workshop page")}
			}
			act.Key = fmt.Sprint(len(panel.Actions) + 1)
			panel.Actions = append(panel.Actions, act)
			panel.Evidence = append(panel.Evidence, Tf("%s is mentioned in %s and may supply the missing content", fix.Name, parentBasis(fix.Basis)))
		case "requirements":
			u := fix.URL
			if u == "" {
				u = WorkshopSearch(fix.Name)
			}
			panel.Actions = append(panel.Actions, Action{Kind: ActOpenURL, Key: "o", Label: T("Check this mod's Workshop requirements"), URL: u, Done: T("Opened the Workshop page")})
		}
	}
	return hasCandidates
}

func appendUnique(lines []string, line string) []string {
	for _, old := range lines {
		if old == line {
			return lines
		}
	}
	return append(lines, line)
}

func parentBasis(basis string) string {
	switch basis {
	case "dependency":
		return T("the author's requirements")
	case "loadAfter":
		return T("the author's load order")
	case "MayRequire":
		return T("optional content references")
	}
	return basis
}
