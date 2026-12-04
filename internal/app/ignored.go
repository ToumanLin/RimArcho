package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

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
	Here bool      `json:"here,omitempty"` // in the current Game Config: What uses its Mod tokens
	Mod  string    `json:"mod,omitempty"`  // the Mod it is about, by name
	What string    `json:"what"`           // what the warning said
	At   time.Time `json:"at,omitempty"`   // when; zero when not recorded (mutes before 1.1.9)
	Gone bool      `json:"gone,omitempty"` // a finding no longer reported (its ignore waits)
}

// Ignored is everything the player stopped, in every Game Config, newest first.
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
	// the current Game Config's ignored findings say what they were in the analysis's words
	claims := map[string]string{}
	if ps, err := a.Problems(false, nil); err == nil && ps.State != nil {
		for _, p := range ps.Ignored {
			lin := ""
			if m := ps.State.Ix.ByID[p.SubjectInstance()]; m != nil {
				lin = m.LineageID
			}
			claims[lin+"|"+p.Code+"|"+p.Key] = p.Claim
		}
	}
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
			if c, ok := claims[g.LineageID+"|"+g.Code+"|"+g.Key]; ok && envID == cur {
				e.What, e.Here = c, true
			} else {
				e.What, e.Gone = g.Code+" "+g.Key, envID == cur
			}
			out = append(out, e)
		}
	}
	for _, d := range a.DismissedList() {
		out = append(out, IgnoredEntry{ID: "d:" + strings.TrimPrefix(d.ID, "need:"), Kind: IgnoredDismissed, What: d.Text, At: d.At})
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
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// RestoreIgnored brings back what these entries stopped (Ignored's IDs); all restores every
// one. It reports how many it restored and stops at the first ID it does not know.
func (a *App) RestoreIgnored(ids []string, all bool) (int, error) {
	if all {
		es, err := a.Ignored()
		if err != nil {
			return 0, err
		}
		ids = ids[:0]
		for _, e := range es {
			ids = append(ids, e.ID)
		}
	}
	n := 0
	var dismissed []string
	for _, id := range ids {
		kind, rest, _ := strings.Cut(id, ":")
		var ok bool
		var err error
		switch kind {
		case "i":
			var k int64
			if k, err = strconv.ParseInt(rest, 10, 64); err == nil {
				ok, err = a.Store.RemoveIgnoreID(k)
			}
		case "d":
			dismissed, ok = append(dismissed, "need:"+rest), true
		case "v":
			mm, pkg, cut := strings.Cut(rest, ":")
			if ok = cut && mm != "" && pkg != ""; ok {
				if err = a.Store.SetVersionMutes([]string{pkg}, mm, false); err == nil {
					err = a.stampVersionMutes([]string{store.VersionMuteKey(pkg)}, mm, false)
				}
			}
		case "r":
			var k int64
			if k, err = strconv.ParseInt(rest, 10, 64); err == nil {
				ok, err = a.Store.RemoveRule(store.Shared, k)
			}
		}
		if err != nil {
			return n, err
		}
		if !ok {
			return n, &RefError{Ref: id, Hint: "archo problems ignored lists what can be restored"}
		}
		n++
	}
	if len(dismissed) > 0 {
		if err := a.SetNeedsDismissed(dismissed, "", false); err != nil {
			return n, err
		}
	}
	return n, nil
}
