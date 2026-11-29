package cmds

import (
	"fmt"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func init() {
	register(&Command{Name: "security", Args: "[<ref>]", Summary: "what a mod's code and files can do (network, starting programs, fake letters …), read before the game starts", MaxArgs: 1,
		Flags: []Flag{{Name: "scan", Help: "read the mod (or the current list's mods) now: those not read yet, or all of them again with --rescan"},
			{Name: "rescan", Help: "with --scan: read again even when a report is stored"},
			{Name: "all", Help: "without a ref: every mod of the list, not only those with findings"}},
		Run: securityCmd})
}

// SecurityNote is the honest line every security output ends with (05 §5.7).
const SecurityNote = "RimArcho reads what a mod's code can do before the game runs it; it is not an antivirus, and \"can\" is not \"did\""

func securityCmd(c *Ctx, a *Args) (*render.Doc, error) {
	st := c.Loadout()
	if st == nil {
		return nil, c.stErr
	}
	ix := st.Ix
	var mods []*store.Mod
	if len(a.Pos) == 1 {
		m, err := ix.ResolveOne(a.Pos[0])
		if err != nil {
			return nil, err
		}
		mods = []*store.Mod{m}
	} else {
		for _, e := range st.List {
			if m := ix.ByID[e.Instance]; m != nil {
				mods = append(mods, m)
			}
		}
	}
	if a.Bool("scan") {
		t0 := time.Now()
		n, _, err := c.App.SecurityScan(ix, mods, a.Bool("rescan"), time.Time{}, nil)
		if err != nil {
			return nil, err
		}
		if p := c.progressCtx(); p != nil {
			p(fmt.Sprintf("security: %d mods read in %s", n, time.Since(t0).Round(time.Millisecond)))
		}
	}
	if len(a.Pos) == 1 {
		return securityMod(c, ix, mods[0]), nil
	}
	return securityList(c, ix, mods, a.Bool("all")), nil
}

// levelWord is the level as the CLI and MCP say it.
func levelWord(s app.SecuritySummary) string {
	switch {
	case s.KnownBad != "":
		return "known bad"
	case !s.Scanned:
		return "not read yet"
	case s.Level == modsec.High:
		return "high risk"
	case s.Level == modsec.Medium:
		return "medium risk"
	case s.Level == modsec.Unknown:
		return "not fully read"
	case s.Level == modsec.Info:
		return "nothing that combines into a risk"
	}
	return "nothing found"
}

func securityMod(c *Ctx, ix *app.Index, m *store.Mod) *render.Doc {
	s := c.App.Security(m)
	d, root := render.New(fmt.Sprintf("security: %s  %s", modLabel(ix, m.ID), levelWord(s)))
	knownBadErr(c, root)
	if s.KnownBad != "" {
		root.KV("known bad", s.KnownBad)
	}
	if !s.Scanned {
		d.AddNext("archo security " + ix.Ref(m.ID) + " --scan")
		root.Add(SecurityNote)
		return d
	}
	if len(s.Caps) > 0 {
		root.KV("can", strings.Join(s.Caps, ", "))
	}
	for _, h := range s.Hits {
		n := root.Addf("%-6s %s  %s", h.Level, h.Rule, h.Claim)
		for _, e := range h.Evidence {
			n.Add(e)
		}
	}
	for _, w := range s.Incomplete {
		root.KV("not read", w)
	}
	root.Add(SecurityNote)
	if s.Level.AtLeast(modsec.Medium) || s.KnownBad != "" {
		d.AddNext("archo disable " + ix.Ref(m.ID))
	}
	return d
}

func securityList(c *Ctx, ix *app.Index, mods []*store.Mod, all bool) *render.Doc {
	counts := map[string]int{}
	var rows [][]string
	for _, m := range mods {
		s := c.App.Security(m)
		w := levelWord(s)
		counts[w]++
		if all || s.KnownBad != "" || s.Level.AtLeast(modsec.Medium) {
			rule := ""
			if len(s.Hits) > 0 {
				rule = s.Hits[0].Rule + ": " + s.Hits[0].Claim
			}
			rows = append(rows, []string{modLabel(ix, m.ID), w, rule})
		}
	}
	var parts []string
	for _, w := range []string{"known bad", "high risk", "medium risk", "not fully read", "not read yet"} {
		if counts[w] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[w], w))
		}
	}
	title := fmt.Sprintf("security: %d mods in the list", len(mods))
	if len(parts) > 0 {
		title += ": " + strings.Join(parts, ", ")
	}
	d, root := render.New(title)
	knownBadErr(c, root)
	root.AddColumns(rows)
	root.Add(SecurityNote)
	if counts["not read yet"] > 0 {
		d.AddNext("archo security --scan")
	}
	return d
}

// knownBadErr says that known-bad.json is there but unreadable, so it protects nobody.
func knownBadErr(c *Ctx, root *render.Node) {
	if err := c.App.KnownBadError(); err != nil {
		root.KV("known-bad list", "not read, nothing is matched against it: "+err.Error())
	}
}

// securityLine is the mod command's (and MCP get_mod's) line: the level, the first rule and
// what the code can do.
func securityLine(s app.SecuritySummary, ref string) string {
	l := levelWord(s)
	if len(s.Hits) > 0 && s.Hits[0].Level.AtLeast(modsec.Medium) {
		l += ": " + s.Hits[0].Claim
	}
	if len(s.Caps) > 0 {
		l += "; can: " + strings.Join(s.Caps, ", ")
	}
	if s.Scanned && (s.Level.AtLeast(modsec.Medium) || s.KnownBad != "") {
		l += " (archo security " + ref + ")"
	}
	return l
}
