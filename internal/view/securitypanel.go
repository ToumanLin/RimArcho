package view

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/modsec"
)

// SecurityPanel is the window's "see what it can do" (05 §5.7, 16 §5): the Mod, its level,
// what its code can do, and each finding as a sentence with its evidence folded under it.
// Rule codes and commands stay in the CLI and MCP (`archo security`).
type SecurityPanel struct {
	Name     string            `json:"name"`
	Level    string            `json:"level"` // high, medium, unknown, info, none, unscanned
	Title    string            `json:"title"` // one sentence for the level
	Caps     []string          `json:"caps,omitempty"`
	Findings []SecurityFinding `json:"findings,omitempty"`
	Unread   []string          `json:"unread,omitempty"` // what could not be read
	Note     string            `json:"note"`
	// Report is the Mod's reference when it can be reported to the maintainer (a Workshop
	// Mod not on the known-bad list, 16 §4.5); the panel then offers "report suspicious mod…".
	Report string `json:"report,omitempty"`
}

// SecurityFinding is one rule the Mod meets.
type SecurityFinding struct {
	Level    string        `json:"level"`
	Text     string        `json:"text"`
	Start    string        `json:"start,omitempty"` // the method the call path starts at
	Evidence []SecurityEvi `json:"evidence,omitempty"`
}

// SecurityEvi is one evidence line: the method (or file) and what it calls or holds.
type SecurityEvi struct {
	Where string `json:"where,omitempty"`
	What  string `json:"what"`
}

// BuildSecurityPanel is the panel of the Mod ref names.
func BuildSecurityPanel(a *app.App, ref string) (*SecurityPanel, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	mod, err := st.Ix.ResolveOne(ref)
	if err != nil {
		return nil, err
	}
	s := a.Security(mod)
	p := &SecurityPanel{Name: mod.DisplayName(), Level: string(s.Level),
		Note: T("RimArcho read this from its files before the game runs it. It is not an antivirus: this is what the mod can do, not what it did. Disable it unless you trust its author.")}
	for _, c := range s.Caps {
		p.Caps = append(p.Caps, T(c))
	}
	if IsNumber(mod.WorkshopID()) && s.KnownBad == "" {
		p.Report = "ws:" + mod.WorkshopID()
	}
	switch {
	case s.KnownBad != "":
		p.Level, p.Title = string(modsec.High), T("on the known-bad list: ")+s.KnownBad
	case !s.Scanned:
		p.Level, p.Title = "unscanned", T("not read yet: the next check reads it")
	case s.Level.AtLeast(modsec.Medium):
		p.Title = securityTitle("security."+s.Hits[0].Rule, p.Name)
	case s.Level == modsec.Unknown:
		p.Title = T("part of it could not be read")
	case len(s.Caps) == 0:
		p.Level, p.Title = "none", T("nothing found")
	default:
		p.Title = T("nothing that combines into a risk")
	}
	for _, h := range s.Hits {
		if !h.Level.AtLeast(modsec.Medium) {
			continue
		}
		f := SecurityFinding{Level: string(h.Level), Text: securityTitle("security."+h.Rule, p.Name)}
		for _, e := range h.Evidence {
			if start, ok := strings.CutPrefix(e, "from "); ok && f.Start == "" {
				f.Start = start
				continue
			}
			f.Evidence = append(f.Evidence, securityEvi(e))
		}
		for _, file := range h.Files {
			f.Evidence = append(f.Evidence, SecurityEvi{What: file})
		}
		p.Findings = append(p.Findings, f)
	}
	p.Unread = append(p.Unread, s.Incomplete...)
	return p, nil
}

// securityEvi splits "Type.Method: API or string" into the method and what it calls.
func securityEvi(e string) SecurityEvi {
	if where, what, ok := strings.Cut(e, ": "); ok && where != "" && !strings.ContainsAny(where, ` /\`) {
		return SecurityEvi{Where: where, What: what}
	}
	return SecurityEvi{What: e}
}

// SecurityAsk is one Mod in the launch question: its level, its sentence and the disable
// action for it.
type SecurityAsk struct {
	Level string   `json:"level"`
	Text  string   `json:"text"`
	Refs  []string `json:"refs,omitempty"`
}
