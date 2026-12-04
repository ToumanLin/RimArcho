package app

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Kinds of IgnoredEntry: what the player stopped (16 §2.4) and Settings › ignored warnings
// lists, to restore (16 §2.14).
const (
	IgnoredProblem   = "problem"   // a finding ignored until its Mod changes (finding_ignore, 05 §4.2)
	IgnoredDismissed = "dismissed" // a Can it run item hidden until it changes (needs.dismissed)
	IgnoredVersion   = "version"   // a Mod's version reminder muted for one game version (version_mute)
	IgnoredRule      = "rule"      // an ignore rule: a load-order requirement sorting leaves out (08 §2.2)
)

// IgnoredEntry is one thing the player stopped. ID is what RestoreIgnored takes: i:<n> (an
// ignore record), d:<hex> (a dismissed item), v:<game version>:<package> (a version mute),
// r:<n> (an ignore rule).
type IgnoredEntry struct {
	ID   string    `json:"id"`
	Kind string    `json:"kind"`
	Code string    `json:"code,omitempty"` // a finding's code
	Env  string    `json:"env,omitempty"`  // its Game Config's name; "" for every Game Config
	Mod  string    `json:"mod,omitempty"`  // the Mod it is about, by name
	What string    `json:"what"`           // what the warning said
	At   time.Time `json:"at,omitempty"`   // when; zero when not recorded (mutes before 1.1.9)
	Gone bool      `json:"gone,omitempty"` // a finding no longer reported (its ignore waits)
}

// Ignored is everything the player stopped, in every Game Config, newest first. An ignore
// whose Mod has changed since is over (the warning is back on Can it run) and not listed.
func (a *App) Ignored() ([]IgnoredEntry, error) {
	envs, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, e := range envs {
		names[e.ID] = e.Name
	}
	cur := ""
	if e, err := a.Store.CurrentEnv(); err == nil && e != nil {
		cur = e.ID
	}
	claims := a.ignoredClaims()
	var out []IgnoredEntry
	all, err := a.Store.AllIgnores()
	if err != nil {
		return nil, err
	}
	for envID, rows := range all {
		for _, g := range rows {
			e := IgnoredEntry{ID: fmt.Sprintf("i:%d", g.ID), Kind: IgnoredProblem, Code: g.Code, Env: names[envID], At: g.CreatedAt}
			if g.LineageID != "" {
				e.Mod = a.Store.LineageName(g.LineageID)
			}
			if w := ignoredWarningWhat(g); w != "" {
				e.What = w // a pack's warning or a game link, said shortly
			} else if c, ok := claims[g.LineageID+"|"+g.Code+"|"+g.Key]; ok && envID == cur {
				e.What = c
			} else {
				e.What, e.Gone = g.Code+" "+g.Key, envID == cur
			}
			out = append(out, e)
		}
	}
	rest, err := a.IgnoredOthers()
	if err != nil {
		return nil, err
	}
	out = append(out, rest...)
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// IgnoredOthers is what Ignored lists besides ignored findings: hidden items, version mutes
// and ignore rules. It reads no problem set (problems --ignored counts them).
func (a *App) IgnoredOthers() ([]IgnoredEntry, error) {
	envs, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, e := range envs {
		names[e.ID] = e.Name
	}
	var out []IgnoredEntry
	for _, d := range a.DismissedList() {
		out = append(out, IgnoredEntry{ID: "d:" + strings.TrimPrefix(d.ID, "need:"), Kind: IgnoredDismissed, Env: names[d.Env], What: d.Text, At: d.At})
	}
	mutes, err := a.Store.AllVersionMutes()
	if err != nil {
		return nil, err
	}
	at := a.versionMuteTimes()
	for mm, pkgs := range mutes {
		for pkg := range pkgs {
			e := IgnoredEntry{ID: "v:" + mm + ":" + pkg, Kind: IgnoredVersion, Mod: a.Store.PackageName(pkg), What: mm}
			if e.Mod == "" {
				e.Mod = pkg
			}
			if t := at[mm+"|"+pkg]; t > 0 {
				e.At = time.Unix(t, 0).UTC()
			}
			out = append(out, e)
		}
	}
	// rules are shared by every Game Config: listed once
	rules, err := a.Store.Rules(store.Shared)
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		if r.Kind == "ignore" {
			out = append(out, IgnoredEntry{ID: fmt.Sprintf("r:%d", r.ID), Kind: IgnoredRule, What: r.Target, At: r.Created})
		}
	}
	return out, nil
}

// ignoredClaims: what the current list's ignored findings say, by lineage|code|key, Mods by
// name. It reads the stored problem set (PlanProblems, kept until something changes), never
// an analysis.
func (a *App) ignoredClaims() map[string]string {
	out := map[string]string{}
	p, err := a.CurrentPlan()
	if err != nil || p == nil {
		return out
	}
	ps, err := a.PlanProblems(p)
	if err != nil || ps.State == nil {
		return out
	}
	ix := ps.State.Ix
	name := func(id string) string {
		if m := ix.ByID[id]; m != nil {
			return m.Name
		}
		return id
	}
	add := func(f *finding.Finding) {
		lin := ""
		if m := ix.ByID[f.SubjectInstance()]; m != nil {
			lin = m.LineageID
		}
		out[lin+"|"+f.Code+"|"+f.Key] = finding.Expand(f.Claim, name)
	}
	for _, pr := range ps.Ignored {
		add(pr.Finding)
	}
	// what Mods/ holds is not in the stored set (Problems adds it): read it here too, so its
	// ignores (a copy in the way, two copies in Mods/, a pack's links left) say what they were
	if extra, _, err := a.modsFindings(ps.State); err == nil {
		for _, f := range extra {
			add(f)
		}
	}
	return out
}

// RestoreIgnored brings back what these entries stopped (Ignored's IDs); all restores every
// one. Every ID is checked against the list first: one it does not hold is a RefError and
// nothing is restored. It reports how many it restored.
func (a *App) RestoreIgnored(ids []string, all bool) (int, error) {
	es, err := a.Ignored()
	if err != nil {
		return 0, err
	}
	listed := map[string]bool{}
	for _, e := range es {
		listed[e.ID] = true
	}
	if all {
		ids = ids[:0]
		for _, e := range es {
			ids = append(ids, e.ID)
		}
	}
	var todo []string
	for _, id := range ids {
		if !listed[id] {
			return 0, &RefError{Ref: id, Hint: "archo problems ignored lists what can be restored"}
		}
		if !slices.Contains(todo, id) {
			todo = append(todo, id)
		}
	}
	var dismissed []string
	for n, id := range todo {
		kind, rest, _ := strings.Cut(id, ":")
		var err error
		switch kind {
		case "i":
			k, _ := strconv.ParseInt(rest, 10, 64)
			_, err = a.Store.RemoveIgnoreID(k)
		case "d":
			dismissed = append(dismissed, "need:"+rest)
		case "v":
			mm, pkg, _ := strings.Cut(rest, ":")
			if err = a.Store.SetVersionMutes([]string{pkg}, mm, false); err == nil {
				err = a.stampVersionMutes([]string{store.VersionMuteKey(pkg)}, mm, false)
			}
		case "r":
			k, _ := strconv.ParseInt(rest, 10, 64)
			_, err = a.Store.RemoveRule(store.Shared, k)
		}
		if err != nil {
			return n, err
		}
	}
	if len(dismissed) > 0 {
		if _, err := a.SetNeedsDismissed(dismissed, "", false); err != nil {
			return len(todo) - len(dismissed), err
		}
	}
	return len(todo), nil
}

// ignoredWarningWhat says what an ignored pack warning or game link was ("" for others):
// pack|<name>@<build>|<part>|<text>, …|unloadable|<pkg>, …|<pkg> (packKey), or a path.
func ignoredWarningWhat(g *store.Ignore) string {
	switch {
	case strings.HasPrefix(g.Key, "pack|"):
		f := strings.SplitN(g.Key, "|", 4)
		if i := strings.LastIndex(f[1], "@"); i >= 0 { // pack|<name>@<build>|… (packKey)
			f[1] = f[1][:i]
		}
		switch {
		case len(f) == 4 && f[2] == "unloadable":
			return "pack " + f[1] + ": the game would not load its copy of " + f[3]
		case len(f) == 4:
			return "pack " + f[1] + ": " + f[3]
		case len(f) == 3:
			return "pack " + f[1] + ": Mods/ holds another version of " + f[2]
		}
	case strings.HasPrefix(g.Code, "mods.link-"):
		return "broken game link " + g.Key
	}
	return ""
}
