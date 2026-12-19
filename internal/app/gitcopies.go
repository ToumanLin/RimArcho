package app

import (
	"fmt"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// GitCopies describes only copies from this repository and package. Never
// infer an active Git source from a Workshop sibling or package ID alone.
type GitCopies struct {
	Active, ActiveRef, ActiveID, Env, SourceID string
	Plan                                       int64
	Pins                                       map[string]string
}

func (a *App) GitCopies(ref string) (GitCopies, error) {
	st, err := a.Loadout()
	if err != nil {
		return GitCopies{}, err
	}
	return a.gitCopies(st, ref)
}

func (a *App) gitCopies(st *LoadoutState, ref string) (GitCopies, error) {
	var out GitCopies
	m, err := st.Ix.ResolveOne(ref)
	if err != nil {
		return out, err
	}
	r, err := a.gitSubscription(ref)
	if err != nil {
		return out, err
	}
	out.SourceID = m.ID
	out.Env = st.Ix.Env.ID
	if st.Plan != nil {
		out.Plan = st.Plan.ID
	}
	out.Pins = make(map[string]string)
	repo := subscribe.NormalizeRepo(r.GitURL())
	for _, other := range st.Ix.Mods {
		if !subscriptionSource(other) || m.PackageID == "" || !strings.EqualFold(other.PackageID, m.PackageID) {
			continue
		}
		rec, err := a.subscriptionRecord(other, st.Ix.ModDir(other))
		if err != nil {
			return out, err
		}
		if rec == nil || rec.Kind != "git" || subscribe.NormalizeRepo(rec.GitURL()) != repo {
			continue
		}
		if rec.RefType == "commit" && rec.Installed == rec.Ref {
			if _, ok := out.Pins[rec.Ref]; ok {
				return out, fmt.Errorf("ambiguous Git snapshot")
			}
			out.Pins[rec.Ref] = other.ID
		}
		if st.Plan != nil && st.List.Index(other.ID) >= 0 {
			if out.ActiveID != "" {
				return out, fmt.Errorf("multiple active Git copies")
			}
			out.ActiveID, out.ActiveRef, out.Active = other.ID, st.Ix.Ref(other.ID), rec.Installed
		}
	}
	return out, nil
}

// SwitchGitSnapshot is directional: never reverse a stale swap. Recheck
// identities under the workspace lock, then edit one slot with normal undo.
func (a *App) SwitchGitSnapshot(ref, sha string, expected GitCopies) error {
	_, err := a.edit("swap", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		now, err := a.gitCopies(st, ref)
		if err != nil {
			return nil, nil, err
		}
		id := now.Pins[sha]
		if id == "" || id != expected.Pins[sha] || now.ActiveID == "" || now.ActiveID == id ||
			now.ActiveID != expected.ActiveID || now.Active != expected.Active ||
			now.Plan != expected.Plan || now.Env != expected.Env || now.SourceID != expected.SourceID {
			return nil, nil, fmt.Errorf("Git copies or open list changed; refresh history")
		}
		old, target := st.Ix.ByID[now.ActiveID], st.Ix.ByID[id]
		if why := swapBlocker(st, target, old); why != "" {
			return nil, nil, fmt.Errorf("cannot switch Git copy: %s", st.inWords(why))
		}
		if err := subscribe.VerifySnapshot(st.Ix.ModDir(target), sha); err != nil {
			return nil, nil, err
		}
		l[l.Index(old.ID)] = loadout.Entry{Instance: id}
		return l, nil, nil
	})
	return err
}
