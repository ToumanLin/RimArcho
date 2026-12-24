package view

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

const (
	ActVersionMute   = "version-mute"
	ActVersionUnmute = "version-unmute"
	ActVersionList   = "version-list"
)

// VersionEntry is one mod in a version warning's list, with its own reversible action.
type VersionEntry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Supported string `json:"supported"`
	Action    Action `json:"action"`
}

type VersionGroup struct {
	Title  string         `json:"title"`
	Action Action         `json:"action"`
	Rows   []VersionEntry `json:"rows"`
}

// VersionWarnings is generated only when the player opens the version list.
type VersionWarnings struct {
	Title  string         `json:"title"`
	All    Action         `json:"all"`
	Groups []VersionGroup `json:"groups"`
}

// Common wording is built once per snapshot; identical declarations share their text.
func versionReasonBuilder(mm string, muted bool) func(*store.Mod) Reason {
	base := Reason{Status: StatusWarn,
		Why: T("It may still work, but its author has not confirmed this version.")}
	a := Action{Kind: ActVersionMute, Key: "M", Label: Tf("Ignore the %s warning for this mod", mm), GameVersion: mm,
		Done: Tf("%s warning ignored for this mod", mm)}
	if muted {
		base.Status, base.Text, base.Why = StatusNone, a.Done, ""
		a.Kind, a.Key, a.Label = ActVersionUnmute, "U", Tf("Restore %s warning", mm)
		a.Done = Tf("%s warning restored for this mod", mm)
	}
	texts := map[string]string{}
	return func(m *store.Mod) Reason {
		r, action := base, a
		if !muted {
			r.Text = texts[m.SupportedVersions]
			if r.Text == "" {
				r.Text = Tf("Does not list %s as supported (lists %s)", mm, supportedText(m))
				texts[m.SupportedVersions] = r.Text
			}
		}
		action.Refs = []string{"pkg:" + store.VersionMuteKey(m.PackageID)}
		r.Actions = []Action{action}
		return r
	}
}

func supportedText(m *store.Mod) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(m.SupportedVersions, ",", " ")), ", ")
}

// VersionReason is also shown for disabled mods and for mutes whose warning disappeared
// after an update, so the preference remains visible and reversible in the detail.
func VersionReason(a *app.App, st *app.LoadoutState, m *store.Mod) (*Reason, error) {
	mm := st.GameMM()
	if mm == "" || m.Kind == source.Official {
		return nil, nil
	}
	if !declaresVersion(m, mm) && a.VersionConfirmed(m.PackageID, mm) {
		r := confirmedReason(mm)
		return &r, nil
	}
	mutes, err := a.Store.VersionMutes(mm)
	if err != nil {
		return nil, err
	}
	muted := mutes[store.VersionMuteKey(m.PackageID)]
	if !muted {
		vs := strings.Fields(strings.ReplaceAll(m.SupportedVersions, ",", " "))
		if len(vs) == 0 {
			return nil, nil
		}
		for _, v := range vs {
			if v == mm {
				return nil, nil
			}
		}
	}
	r := versionReasonBuilder(mm, muted)(m)
	return &r, nil
}

// declaresVersion: the Mod lists mm, or lists no versions at all (no warning either way).
func declaresVersion(m *store.Mod, mm string) bool {
	vs := strings.Fields(strings.ReplaceAll(m.SupportedVersions, ",", " "))
	return len(vs) == 0 || slices.Contains(vs, mm)
}

func versionBatch(st *app.LoadoutState, ps []*app.Problem, muted bool) Action {
	mm := st.GameMM()
	a := Action{Kind: ActVersionMute, Key: "M", Label: Tf("Ignore these %d mods' %s warnings", len(ps), mm), GameVersion: mm,
		// one press, no question: ignoring never asks (16 §2.4); Settings › ignored warnings restores
		Done: Tf("%d mods' %s warnings ignored", len(ps), mm)}
	if muted {
		a.Kind, a.Key, a.Label = ActVersionUnmute, "U", T("Restore all")
		a.Done = Tf("%d mods' %s warnings restored", len(ps), mm)
	}
	for _, p := range ps {
		if m := st.Ix.ByID[p.SubjectInstance()]; m != nil {
			a.Refs = append(a.Refs, "pkg:"+store.VersionMuteKey(m.PackageID))
		}
	}
	return a
}

// mutedVersionsNeed is the way back for ignored version warnings: worth knowing, never
// something to handle before launch (VM V1 2026-12-23: ignoring them added one there).
func mutedVersionsNeed(st *app.LoadoutState, ps []*app.Problem) Need {
	mm := st.GameMM()
	// the item says the count; the sentence is the button's tooltip (#78)
	text := Tf("%d ignored (%s)", len(ps), mm)
	return Need{rank: 5, Group: GroupList, Text: text, Dim: true, Status: StatusHint, code: "version.muted",
		Actions: []Action{{Kind: ActVersionList, Key: "enter", Label: T("View or restore"), Title: Tf("%d mods' %s warnings ignored", len(ps), mm), GameVersion: mm, VersionMuted: true}}}
}

// confirmedText names what community data says, apart from the player's own ignores.
func confirmedText(n int, mm string) string {
	return Tf("%d mods confirmed working on %s by community data (No Version Warning)", n, mm)
}

// confirmedMoreText is the version item's muted line for the warnings No Version Warning
// answers (08 §2.3): the item's own "See the list" shows them as the list's last group.
func confirmedMoreText(n int) string {
	return Tf("%d more confirmed working by community data", n)
}

// confirmedVersionsNeed: every version warning is answered by No Version Warning, so no item
// breaks the game; one quiet line worth knowing, not counted, with no button (05 §4.2).
// Its Mods name which ones, so a report on it says them (GitHub #86: "1 mod confirmed" with
// no name in the report).
func confirmedVersionsNeed(st *app.LoadoutState, ps []*app.Problem) Need {
	var ids []string
	for _, p := range ps {
		if id := p.SubjectInstance(); id != "" {
			ids = append(ids, id)
		}
	}
	return Need{rank: 5, Group: GroupList, Text: confirmedText(len(ps), st.GameMM()), Dim: true, Status: StatusHint,
		code: "version.confirmed", Evidence: evidence(EvCommunity, app.NoVersionWarningName), Actions: []Action{}, Mods: ids}
}

// confirmedReason is a Mod's version line when community data answers its warning.
func confirmedReason(mm string) Reason {
	return Reason{Status: StatusNone, Text: Tf("Confirmed working on %s by community data (No Version Warning)", mm),
		Evidence: evidence(EvCommunity, app.NoVersionWarningName)}
}

func ReadVersionWarnings(a *app.App, mm string, muted bool) (*VersionWarnings, error) {
	ps, err := a.Problems(false, nil)
	if err != nil {
		return nil, err
	}
	st := ps.State
	if st.GameMM() != mm {
		return nil, errors.New(T("The game version changed. Reopen the version warnings"))
	}
	list := ps.Muted
	if !muted {
		list = nil
		for _, p := range ps.List {
			if p.Code == "version.unsupported" {
				list = append(list, p)
			}
		}
	}
	out := &VersionWarnings{Title: Tf("Does not list %s as supported", mm), All: versionBatch(st, list, muted), Groups: []VersionGroup{}}
	out.All.Label = T("Ignore all")
	if muted {
		out.Title, out.All.Label = Tf("%d ignored (%s)", len(list), mm), T("Restore all")
	}
	// Keep the likely-compatible previous-version group first; other declarations are factual.
	prev := app.PrevMinor(mm)
	older := ""
	if prev != "" {
		older = app.PrevMinor(prev)
	}
	groups := map[string][]*app.Problem{}
	for _, p := range list {
		m := st.Ix.ByID[p.SubjectInstance()]
		versions := strings.Fields(strings.ReplaceAll(m.SupportedVersions, ",", " "))
		key, old := "2:"+supportedText(m), older != "" && len(versions) > 0
		for _, v := range versions {
			if !env.VersionLess(older, v) {
				continue
			}
			old = false
		}
		for _, v := range versions {
			if v == prev {
				key = "0:"
				break
			}
		}
		if old {
			key = "1:"
		}
		groups[key] = append(groups[key], p)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	reasonOf := versionReasonBuilder(mm, muted)
	for _, key := range keys {
		problems := groups[key]
		title := Tf("Lists %s", strings.TrimPrefix(key, "2:"))
		if key == "0:" {
			title = Tf("Lists %s", prev)
		} else if key == "1:" {
			title = Tf("Lists only %s or earlier", older)
		}
		g := VersionGroup{Title: fmt.Sprintf("%s  %d", title, len(problems)), Action: versionBatch(st, problems, muted)}
		g.Action.Label = T("Ignore group")
		if muted {
			g.Action.Label = T("Restore group")
		}
		for _, p := range problems {
			m := st.Ix.ByID[p.SubjectInstance()]
			action := reasonOf(m).Actions[0]
			action.Label = T("Ignore")
			if muted {
				action.Label = T("Restore")
			}
			// A row repeats what it lists only when that differs from its group's title.
			supported := Tf("Lists %s", supportedText(m))
			if supported == title {
				supported = ""
			}
			g.Rows = append(g.Rows, VersionEntry{ID: m.ID, Name: m.DisplayName(), Supported: supported, Action: action})
		}
		sort.SliceStable(g.Rows, func(i, j int) bool { return g.Rows[i].Name < g.Rows[j].Name })
		out.Groups = append(out.Groups, g)
	}
	// What community data answers comes last, apart from the player's ignores and with
	// nothing to ignore or restore: the Mod's own declaration is unchanged (05 §4.2).
	if !muted && len(ps.Confirmed) > 0 {
		g := VersionGroup{Title: fmt.Sprintf("%s  %d", Tf("Confirmed working on %s by community data (No Version Warning)", mm), len(ps.Confirmed))}
		for _, p := range ps.Confirmed {
			m := st.Ix.ByID[p.SubjectInstance()]
			if m == nil {
				continue
			}
			g.Rows = append(g.Rows, VersionEntry{ID: m.ID, Name: m.DisplayName(), Supported: Tf("Lists %s", supportedText(m))})
		}
		sort.SliceStable(g.Rows, func(i, j int) bool { return g.Rows[i].Name < g.Rows[j].Name })
		out.Groups = append(out.Groups, g)
	}
	return out, nil
}
