package view

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The Mod security scan on the page (05 §5.7, 16 §5): what a Mod can do, read before the game
// runs it. Items are about capabilities, never verdicts: "can" is not "did".

// securityTitle is the item's sentence for a security code, with the Mod's name.
func securityTitle(code, name string) string {
	switch strings.TrimPrefix(code, "security.") {
	case modsec.RuleKnownBad:
		return Tf("%s is on the known-bad list", name)
	case modsec.RuleDownloadRun:
		return Tf("%s can download files and start programs", name)
	case modsec.RuleDataTheft:
		return Tf("%s can read where logins are kept", name)
	case modsec.RuleExfil:
		return Tf("%s can send data to an unusual address", name)
	case modsec.RuleInjection:
		return Tf("%s can tamper with other programs", name)
	case modsec.RulePersistence:
		return Tf("%s can make programs start with Windows", name)
	case modsec.RuleFakeLetter:
		return Tf("%s can show a letter that sends you to a link", name)
	case modsec.RulePrograms:
		return Tf("%s holds programs", name)
	case modsec.RuleCopy:
		return Tf("%s is a changed copy of another mod", name)
	case modsec.RuleChain:
		return Tf("%s can look up a hidden address on a blockchain", name)
	case modsec.RuleMemoryRun:
		return Tf("%s can run a hidden program from memory", name)
	}
	return Tf("%s can do something harmful", name)
}

// securityItem is the Can it run item of one security finding: at the top of the list, with
// "disable it", "see what it can do" and "ignore it": an ignored finding is no item, so the
// launch does not ask about it either (09 §2). A Mod on the known-bad list can be ignored too,
// with one press and no question (the player's choice, 16 §2.4); what the list says stays in
// the item and its details.
func (b *itemBuilder) securityItem(c problemCtx) {
	st, p, x := b.st, c.p, c.x
	title := securityTitle(p.Code, b.nm(x))
	if p.Code == "security."+modsec.RuleCopy && c.y != "" { // name the original (audit, GitHub #59)
		title = Tf("%s is a changed copy of %s", b.nm(x), b.nm(c.y))
	}
	why := T("RimArcho read this from its files before the game runs it. It is not an antivirus: this is what the mod can do, not what it did. Disable it unless you trust its author.")
	if p.Code == "security."+modsec.RuleKnownBad {
		why = T("others have confirmed it is harmful; disable it and remove it")
		// the list's own reason for this entry (audit, GitHub #59)
		if _, r, ok := strings.Cut(p.Claim, " is on the known-bad list: "); ok && strings.TrimSpace(r) != "" {
			why = Tf("others have confirmed it is harmful (%s); disable it and remove it", strings.TrimSpace(r))
		}
	}
	// one line on the page; what RimArcho is and is not sits behind (i) (16 §5)
	short := T("read from its files before the game runs it")
	if p.Code == "security."+modsec.RuleKnownBad {
		short = why
	} else if isNewInUpdate(p) {
		short = T("its latest update added this; ") + short
	}
	acts := []Action{disable(st, x, T("disable it")), viewAction(T("see what it can do"), "security", TokRef(st, x))}
	// a high finding of a Workshop Mod can go to the maintainer for review (16 §4.5); a listed
	// one is already known
	if c.s == StatusErr && p.Code != "security."+modsec.RuleKnownBad {
		if m := st.Ix.ByID[finding.InstID(x)]; m != nil && IsNumber(m.WorkshopID()) && (b.a == nil || b.a.Security(m).KnownBad == "") {
			acts = append(acts, reportSuspect(m.WorkshopID()))
		}
	}
	acts = append(acts, ignoreIt(p, b.nm(x)))
	b.add(Need{rank: -1, Group: GroupList, Text: title, Title: title, Why: short, Counted: true, Mods: c.ids, Status: c.s,
		Actions:  acts,
		Evidence: evidence(EvInferred, why)})
}

// networkItem is the worth-knowing line of a Mod whose code uses the network and meets no rule
// (05 §5.7, 16 §5): not counted, not a warning, quiet (Dim: the summary's worth-knowing count
// leaves it out, decision 2026-12-11 Q1); "see what it can do" shows its capabilities.
func (b *itemBuilder) networkItem(c problemCtx) {
	st, p, x := b.st, c.p, c.x
	title := Tf("%s uses the network", b.nm(x))
	if strings.HasSuffix(p.Claim, "when the game starts") {
		title = Tf("%s uses the network when the game starts", b.nm(x))
	}
	b.add(Need{rank: 9, Group: GroupList, Text: title, Title: title, Counted: false, Dim: true, Mods: c.ids, Status: StatusHint,
		Why:      T("read from its files before the game runs it; most mods that do this check for updates or use an online service"),
		Actions:  []Action{viewAction(T("see what it can do"), "security", TokRef(st, x))},
		Evidence: evidence(EvInferred, T("read from its files before the game runs it"))})
}

func isNewInUpdate(p *app.Problem) bool {
	for _, e := range p.Evidence {
		if e.Text == app.NewInUpdate {
			return true
		}
	}
	return false
}

// securityAsk is the launch question when an enabled Mod has a high security finding ("" when
// none has): the window asks once, like a list without Core (09 §2).
func securityAsk(items []Need) (title string, lines []string, asks []SecurityAsk) {
	for _, it := range items {
		if strings.HasPrefix(it.code, "security.") && it.Status == StatusErr && it.Counted {
			lines = append(lines, "  "+it.Text)
			ask := SecurityAsk{Level: string(modsec.High), Text: it.Text}
			for _, act := range it.Actions {
				if act.Kind == ActDisable {
					ask.Refs = act.Refs
				}
			}
			asks = append(asks, ask)
		}
	}
	if len(lines) == 0 {
		return "", nil, nil
	}
	return T("a mod in the list can do something harmful"),
		append([]string{T("RimArcho read this before the game runs it. It is not an antivirus: \"can\" is not \"did\". Launch only if you trust these mods:")}, lines...), asks
}

// disableAll is the launch question's default: disable every Mod it lists.
func disableAll(asks []SecurityAsk) *Action {
	var refs []string
	for _, a := range asks {
		refs = append(refs, a.Refs...)
	}
	if len(refs) == 0 {
		return nil
	}
	return &Action{Kind: ActDisable, Label: T("disable these and launch"), Refs: refs, Done: T("disabled the mods that can do harm")}
}

// FieldSecurity is the details' capability line (16 §4.1).
const FieldSecurity = "security"

// securityField is the Mod's capability line: an icon by level (Extra) and what its code can
// do (List); nil when the Mod's files were never read.
func securityField(a *app.App, st *app.LoadoutState, mod *store.Mod) *Field {
	if a == nil || mod.SnapID == 0 {
		return nil
	}
	s := a.Security(mod)
	f := &Field{Kind: FieldSecurity, Label: T("can do"), Extra: string(s.Level)}
	// a Workshop Mod can be reported to the maintainer from its details (16 §4.5); Arg is
	// ws:<id>, the reference the TUI's command names (only the Archo ID field shows a #ref,
	// 16 §4.1)
	if IsNumber(mod.WorkshopID()) {
		f.Actions = []FieldAction{{Act: FieldActSuspect, Label: T("report suspicious mod…"), Arg: "ws:" + mod.WorkshopID()}}
	}
	switch {
	case s.KnownBad != "":
		f.Extra, f.Value = string(modsec.High), T("on the known-bad list: ")+s.KnownBad
	case !s.Scanned:
		f.Extra, f.Value = "unscanned", T("not read yet: the next check reads it")
	case len(s.Hits) > 0 && s.Hits[0].Level.AtLeast(modsec.Medium):
		f.Value = securityTitle("security."+s.Hits[0].Rule, T("it"))
	case s.Level == modsec.Unknown:
		f.Value = T("part of it could not be read")
	case len(s.Caps) == 0:
		f.Extra, f.Value = "none", T("nothing found")
	default:
		f.Value = T("nothing that combines into a risk")
	}
	for _, c := range s.Caps {
		f.List = append(f.List, T(c))
	}
	return f
}
