package view

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/order"
)

// The weaker order preferences, one by one (GitHub #82, 08 §1.3): where each comes from, why
// it is weaker (and so neither counted nor warned about), whether the sort meets it, and
// what raising it to the player's own rule would make the sort give up. A user rule is
// strong and the last to give in a cycle, so raising one is adding it as an "after" rule.

// WeakRule is one weaker order preference: Text says it ("X should load after Y"), Content
// links its Mods.
type WeakRule struct {
	Key     string     `json:"key"` // <from package>><to package>, as order.violated's
	Text    string     `json:"text"`
	Content []NeedPart `json:"content,omitempty"`
	Source  string     `json:"source"` // who asks for it
	Why     string     `json:"why"`    // why it is weaker
	// Met: the sort meets it (it is in no cycle that gives it up).
	Met bool `json:"met"`
	// Breaks: what the sort would give up if this were the player's rule (each "A should
	// load after B" with its Mods linked, and the kind of rule); BreaksContent links them.
	Breaks        []string     `json:"breaks,omitempty"`
	BreaksContent [][]NeedPart `json:"breaksContent,omitempty"`
	// Raised: already the player's own rule. Raise: the action that makes it one (nil
	// when it cannot be: a Mod that is not installed).
	Raised bool    `json:"raised,omitempty"`
	Raise  *Action `json:"raise,omitempty"`
}

// WeakPanel lists the weaker order preferences asked about.
type WeakPanel struct {
	Title string     `json:"title"`
	Rules []WeakRule `json:"rules"`
}

// WeakRules explains the weaker order preferences keys names (order.violated keys), for the
// current list: what Can it run's weaker item and the sort's "show which" open.
func WeakRules(a *app.App, keys []string) (*WeakPanel, error) {
	r, err := a.Sort(true)
	if err != nil {
		return nil, err
	}
	out := &WeakPanel{Title: T("Weaker order preferences"), Rules: []WeakRule{}}
	given := givenUp(r.Input, r.Result)
	for _, key := range keys {
		e, ok := weakEdge(r.Input, r.Result, key)
		if !ok {
			continue
		}
		out.Rules = append(out.Rules, weakRule(r, e, key, given))
	}
	return out, nil
}

// weakEdge is the constraint behind key: the strongest one between those packages that is
// not strong itself (the weaker item's own).
func weakEdge(in order.Input, res order.Result, key string) (order.Edge, bool) {
	from, to, ok := strings.Cut(key, ">")
	if !ok {
		return order.Edge{}, false
	}
	var best order.Edge
	found := false
	for _, e := range res.Edges {
		if !strings.EqualFold(in.Nodes[e.From].PackageID, from) || !strings.EqualFold(in.Nodes[e.To].PackageID, to) {
			continue
		}
		if order.Assess(in, e).Strength == order.Strong {
			continue
		}
		if !found || order.Assess(in, e).Strength > order.Assess(in, best).Strength {
			best, found = e, true
		}
	}
	return best, found
}

// edgeKey names a constraint apart from the node indices, which a trial sort keeps anyway.
func edgeKey(in order.Input, e order.Edge) string {
	return strings.ToLower(in.Nodes[e.From].PackageID) + ">" + strings.ToLower(in.Nodes[e.To].PackageID) + "|" + e.C.Kind + "|" + e.C.Ref
}

// givenUp: the constraints the sorted order breaks (those its cycles give up), by edgeKey.
func givenUp(in order.Input, res order.Result) map[string]order.Edge {
	out := map[string]order.Edge{}
	for _, cy := range res.Cycles {
		for _, i := range cy.Broken {
			out[edgeKey(in, cy.Edges[i])] = cy.Edges[i]
		}
	}
	return out
}

func weakRule(r *app.SortResult, e order.Edge, key string, given map[string]order.Edge) WeakRule {
	in, st := r.Input, r.State
	x, y := in.Nodes[e.To], in.Nodes[e.From] // x should load after y
	text, content := pairText(st, x, y, "")
	w := WeakRule{Key: key, Text: text, Content: content, Source: weakSource(st, in, e), Why: weakWhy(in, e)}
	_, gave := given[edgeKey(in, e)]
	w.Met = !gave
	for _, o := range r.Result.Edges {
		if o.C.Kind == order.KindUser && o.C.Field == order.RuleAfter && o.From == e.From && o.To == e.To {
			w.Raised = true
		}
	}
	if w.Raised || x.Lineage == "" || y.Lineage == "" || x.Instance == "" || y.Instance == "" {
		return w
	}
	// The trial: the same input with the player's rule "x after y"; what its order gives up
	// that the sort's own does not is what raising it would cost.
	trial := in
	trial.Rules = append(append([]order.Rule{}, in.Rules...), order.Rule{ID: -1, Kind: order.RuleAfter, A: x.Lineage, B: y.Lineage})
	tr := order.Sort(trial)
	for k, b := range givenUp(trial, tr) {
		if _, before := given[k]; before || k == edgeKey(in, e) {
			continue
		}
		bx, by := trial.Nodes[b.To], trial.Nodes[b.From]
		t, c := pairText(st, bx, by, " · "+kindName(b))
		w.Breaks = append(w.Breaks, t)
		w.BreaksContent = append(w.BreaksContent, c)
	}
	w.Raise = &Action{Kind: ActRaiseRule, Key: "r", Label: T("Make it my rule"),
		Tip:  T("Your rules are strong: the sort keeps it, and Can it run warns when it breaks"),
		Done: Tf("Added to your rules: %s", text), Refs: []string{st.Ix.Ref(x.Instance), st.Ix.Ref(y.Instance)}}
	return w
}

// pairText is "x should load after y" and tail, each Mod a link.
func pairText(st *app.LoadoutState, x, y order.Node, tail string) (string, []NeedPart) {
	px, py := nodePart(st, x), nodePart(st, y)
	names := &needNames{}
	names.addFor(px, "x")
	names.addFor(py, "y")
	text := Tf("%s should load after %s", px.Text, py.Text) + tail
	return text, names.parts(text, map[string]int{"x": 1, "y": 2})
}

func nodePart(st *app.LoadoutState, nd order.Node) NeedPart {
	if m := st.Ix.ByID[nd.Instance]; m != nil {
		return namedInstance(m)
	}
	return NeedPart{Text: nd.PackageID}
}

// weakSource says who asks for the order.
func weakSource(st *app.LoadoutState, in order.Input, e order.Edge) string {
	owner := ""
	if e.C.Owner >= 0 && e.C.Owner < len(in.Nodes) {
		owner = nodePart(st, in.Nodes[e.C.Owner]).Text
	}
	switch e.C.Kind {
	case order.KindCommunity:
		return T("A community rule")
	case order.KindLoadAfter:
		return Tf("%s asks for it (loadAfter)", owner)
	case order.KindLoadBefore:
		return Tf("%s asks for it (loadBefore)", owner)
	case order.KindForceAft, order.KindForceBef:
		return Tf("%s asks for it (forced order)", owner)
	case order.KindDependency:
		return Tf("%s depends on the other Mod", owner)
	}
	return T("A load-order rule")
}

// weakWhy says why the constraint counts as weaker (08 §1.3), in the shared logs' numbers.
func weakWhy(in order.Input, e order.Edge) string {
	from, to := in.Nodes[e.From].PackageID, in.Nodes[e.To].PackageID
	set := in.Observed
	if set == nil {
		set = order.EmbeddedObserved()
	}
	if o, harmful := order.LookupObserved(set, e.C.Kind, from, to); o != nil && !harmful {
		return Tf("Shared logs: broken in %d, errors in %d%%; kept in %d, errors in %d%%",
			o.Violated, pctOf(o.ViolatedSrc, o.Violated), o.Kept, pctOf(o.KeptSrc, o.Kept))
	}
	if order.IsOfficial(to) && !order.IsOfficial(from) {
		return T("Before Core or a DLC: breaking it showed no more errors in shared logs")
	}
	switch e.C.Kind {
	case order.KindLoadAfter:
		return T("Shared logs: breaking a loadAfter went with 1.14× the errors; strong from 1.3×")
	case order.KindCommunity:
		return T("Shared logs: breaking a community rule went with 1.13× the errors; strong from 1.3×")
	}
	return T("Breaking it showed few extra errors in shared logs")
}

func pctOf(a, b int) int {
	if b == 0 {
		return 0
	}
	return (100*a + b/2) / b
}

// kindName names a constraint's kind for "what raising it gives up".
func kindName(e order.Edge) string {
	switch e.C.Kind {
	case order.KindDependency:
		return T("dependency")
	case order.KindOfficial:
		return T("official order")
	case order.KindUser:
		return T("your rule")
	case order.KindCommunity:
		return T("community rule")
	case order.KindTranslation:
		return T("translation")
	}
	return e.C.Kind // loadAfter, loadBefore, forceLoadAfter, forceLoadBefore: About.xml's own words
}
