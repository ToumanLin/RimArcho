package cmds

import (
	"fmt"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// tags is the bracketed status of an instance: source and location, then flags.
func tags(c *Ctx, ix *app.Index, m *store.Mod) string {
	parts := []string{location(m)}
	if st := c.Loadout(); st != nil && st.Ix.Env.ID == ix.Env.ID {
		if p := st.Position(m.ID); p > 0 {
			parts = append([]string{fmt.Sprintf("active %d/%d", p, len(st.List))}, parts...)
		}
	}
	if m.Status == identity.Tombstone {
		parts = append(parts, "tombstone since "+c.App.FormatDate(m.TombstoneAt))
	}
	if m.Residue {
		parts = append(parts, "residue")
	}
	if m.Unloadable != "" {
		parts = append(parts, "unloadable: "+m.Unloadable)
	}
	// Another game's own Mods/ folder: this game does not see it; a save or test run links it
	// only when the plan names this copy; an import picks it only when the game has no copy of
	// the packageId (07 §7.1 "Copies the game does not see").
	if m.Kind == source.Elsewhere && m.Status == identity.Live {
		if st := c.Loadout(); st != nil && st.Ix.Env.ID == ix.Env.ID && st.Deployable(m) && st.Position(m.ID) == 0 {
			parts = append(parts, "another game's Mods/: enable this reference to link it")
		}
	}
	if b := app.Basis(m.LineageBasis); b != "" && b != "manual" && len(ix.ByLineage[m.LineageID]) > 1 {
		parts = append(parts, "copy "+b)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// location is "<source label> ws:<id>" for workshop-like sources, else "<label> <folder>".
func location(m *store.Mod) string {
	if m.Kind.WorkshopLike() {
		return m.SourceLabel + " ws:" + m.Rel
	}
	return m.SourceLabel + " " + m.Rel
}

// modRow is one aligned list row: ref, name, tags.
func modRow(c *Ctx, ix *app.Index, m *store.Mod) []string {
	return []string{ix.Ref(m.ID), m.DisplayName(), tags(c, ix, m)}
}

// addMods appends aligned instance rows, truncated with an expand hint.
func addMods(c *Ctx, n *render.Node, ix *app.Index, ms []*store.Mod, limit int, expand string) {
	shown := ms
	if limit > 0 && len(ms) > limit {
		shown = ms[:limit]
	}
	rows := make([][]string, 0, len(shown))
	for _, m := range shown {
		rows = append(rows, modRow(c, ix, m))
	}
	n.AddColumns(rows)
	if len(shown) < len(ms) {
		n.Addf("… %d more (%s)", len(ms)-len(shown), expand)
	}
}

// ambiguousDoc lists the candidates of a reference that matched several instances (05 I3).
// Each next step is the command as given (argv after its name) with the reference replaced,
// in a positional argument or a flag's value, so it runs as it reads ("archo harmony --mod
// #a", not "archo harmony #a": VM round 2026-12-02). A reference the arguments do not hold
// (one a command derived) gets "archo mod <ref>".
func ambiguousDoc(ap *app.App, amb *app.Ambiguous, cmd *Command, argv []string) *render.Doc {
	c := &Ctx{App: ap}
	ix, err := ap.Index()
	if err != nil {
		return &render.Doc{Nodes: []*render.Node{{Line: "error: " + err.Error()}}}
	}
	d, root := render.New(fmt.Sprintf("%s matches %d instances; pick one", amb.Ref, len(amb.Mods)))
	addMods(c, root, ix, amb.Mods, 0, "")
	for _, m := range amb.Mods {
		if len(d.Next) >= 3 {
			break
		}
		d.AddNext(withRef(cmd, argv, amb.Ref, ix.Ref(m.ID)))
	}
	return d
}

// confirmFlags are the flags that confirm a change (--yes, --force): a replayed hint leaves
// them out, so it is the dry run or the question, never a pre-confirmed change.
var confirmFlags = map[string]bool{"yes": true, "force": true}

// withRef is "archo <cmd> <argv>" with every argument equal to ref (or a --flag=ref value)
// replaced by to and the confirmation flags left out; "archo mod <to>" when none is.
func withRef(cmd *Command, argv []string, ref, to string) string {
	out, hit := []string{"archo", cmd.Name}, false
	for _, a := range argv {
		if name, ok := strings.CutPrefix(a, "--"); ok {
			name, _, _ = strings.Cut(name, "=")
			if confirmFlags[name] {
				continue
			}
		}
		switch {
		case a == ref:
			a, hit = to, true
		case strings.HasPrefix(a, "--") && strings.HasSuffix(a, "="+ref):
			a, hit = strings.TrimSuffix(a, ref)+to, true
		}
		out = append(out, quote(a))
	}
	if !hit {
		return "archo mod " + to
	}
	return strings.Join(out, " ")
}

// quote wraps a value containing spaces for a suggested command line.
func quote(s string) string {
	if strings.ContainsAny(s, " \t\"") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}
