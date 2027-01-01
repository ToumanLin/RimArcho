package view

import (
	"regexp"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
)

// Can it run's sections and evidence (16 §2.4): the items are shown in sections, and each says
// where its claim comes from.

// Sections, in screen order: what happens if the player launches anyway, worst first. The
// GUI's left column holds the first four (what checking the files and the shared logs
// found), its right column the run's errors; the TUI lists them in the same order.
const (
	SectionStart     = iota // cannot start: the game refuses, crashes or resets the list; counted
	SectionBefore           // handle before launch: content breaks, or the player must decide; counted
	SectionErrors           // may cause errors: nothing certain and no run has shown it; not counted
	SectionHint             // worth knowing: what shared logs taught (EvCorpus); not counted
	SectionRun              // errors from the last run: this run (while the game runs), then the last run
	SectionElsewhere        // not on the page: Mod library or Texture optimisation handles it (Needs.Elsewhere)
)

// SectionTitles are the sections' headings (English; T translates them).
var SectionTitles = []string{"Won't start", "Fix before launch", "Possible errors", "Notes", "Last run's errors", "Elsewhere"}

// startCodes are the items with which the game does not start with this list (SectionStart):
// it resets the list (no Core, official content out of place, entries or required Mods it
// cannot load), or a link operation of RimArcho's waits for recovery (the launch refuses
// it). Memory that cannot be reserved joins them in MemoryNeed. Two copies of one packageId
// in Mods/ are not among them: the game starts, logs an error and uses the first (GitHub
// #50), so pkg.duplicate-mods is handled before launch; nor are broken links, which the
// launch goes past (the game does not see the Mod behind one, 09 §2).
var startCodes = map[string]bool{
	app.CodeCoreMissing: true, "official.order": true, "entry.missing": true,
	"dep.missing": true, "dep.inactive": true,
	app.CodeLinkRecovery: true,
}

// errorCodes are the items that may cause errors but that nothing confirms (SectionErrors,
// not counted): Mods that do not list the game's version, Mods with a maintained
// replacement, and Mods whose XML names things that are not there (the game leaves those
// parts out and plays on, and many lists have such a Mod, so the launch does not ask). One whose Mod the last run logged errors for is handled before launch
// instead (promoteLogged).
var errorCodes = map[string]bool{"version.unsupported": true, "mod.replaced": true, "def.refs-missing": true}

// BreakGroup: the group holds the list's own problems, missing dependencies or conflicts
// (what the launch asks about and the Launch page's line names).
func BreakGroup(group int) bool {
	return group == GroupList || group == GroupDeps || group == GroupConflict
}

// sectionFor is an item's section from its group and code. Shared-log hints move to
// SectionHint in BuildNeeds.
func sectionFor(it *Need) int {
	switch s := SectionOf(it.Group); {
	case s != SectionBefore:
		return s
	case startCodes[it.code]:
		return SectionStart
	case errorCodes[it.code]:
		return SectionErrors
	}
	return SectionBefore
}

// promoteLogged counts what the last run showed of the may-cause-errors items, so no
// counted item is ever among the uncounted ones (16 §2.4). An item all of whose Mods the
// last run logged errors for moves to handle before launch, counted. One of which only
// some did (the unsupported-version summary of a long list) stays where it is, and those
// Mods get a counted item of their own: one noisy Mod does not count the whole summary.
// name is a Mod's name by its instance id.
func promoteLogged(items []Need, name func(id string) string) []Need {
	logged := map[string]*Need{}
	for i := range items {
		it := &items[i]
		if it.Group == GroupLastRun && it.Counted && !it.Dim && len(it.Mods) > 0 && it.Errors > 0 && logged[it.Mods[0]] == nil {
			logged[it.Mods[0]] = it
		}
	}
	if len(logged) == 0 {
		return items
	}
	var add []Need
	for i := range items {
		it := &items[i]
		if it.Section != SectionErrors {
			continue
		}
		var hit []string
		for _, m := range it.Mods {
			if logged[m] != nil {
				hit = append(hit, m)
			}
		}
		switch {
		case len(hit) == 0:
		case len(hit) == len(it.Mods):
			it.Section, it.Counted, it.Logged = SectionBefore, true, true
		default:
			n := loggedNeed(it, hit, logged[hit[0]], name)
			n.RunErrors = 0
			for _, m := range hit {
				n.RunErrors += logged[m].Errors
			}
			add = append(add, n)
		}
	}
	return append(items, add...)
}

// loggedNeed is the counted item for the Mods of a may-cause-errors item (of) that the last
// run logged errors for; run is the first one's last-run item, whose log it opens.
func loggedNeed(of *Need, hit []string, run *Need, name func(id string) string) Need {
	// the fact first, then the warning it confirms
	text := Tf("%d mods logged errors in the last run", len(hit))
	if len(hit) == 1 {
		text = Tf("%s logged errors in the last run", name(hit[0]))
	}
	n := Need{rank: of.rank, Group: of.Group, Section: SectionBefore, Counted: true, Logged: true, Status: StatusWarn,
		Mods: hit, Fold: len(hit) > 1, code: of.code, Kind: of.code, Text: text,
		Why:      of.Text + T("; ") + T("look for an update or a replacement"),
		Evidence: run.Evidence}
	n.RunErrors = run.Errors
	if n.Fold {
		for _, id := range hit {
			n.Parts = append(n.Parts, name(id))
		}
		n.Actions = []Action{{Kind: ActFold, Key: "enter", Label: T("Show which")}}
	}
	if len(run.Actions) > 0 {
		act := run.Actions[0]
		if n.Fold {
			act.Key, act.Cluster, act.Argv = "", "", []string{"problems", "--code", "log"}
		}
		n.Actions = append(n.Actions, act)
	}
	identifyNeed(&n)
	return n
}

// SectionOf is the section of an item's group. Shared-log hints move to SectionHint by
// their evidence (BuildNeeds), not by their group.
func SectionOf(group int) int {
	switch group {
	case GroupLastRun, GroupThisRun:
		return SectionRun
	case GroupHidden:
		return SectionElsewhere
	}
	return SectionBefore
}

// Evidence kinds: the mod's own declaration, RimArcho's analysis, the game's log, the
// community's data (08 §2), a rule the player added, or what shared logs showed (the log
// corpus, 05 §4.3: the source carries the measured share).
const (
	EvDeclared  = "declared"
	EvInferred  = "inferred"
	EvLog       = "log"
	EvCommunity = "community"
	EvRule      = "rule"
	EvCorpus    = "corpus"
)

var evidenceLabels = map[string]string{
	EvDeclared:  "Declared by the mod",
	EvInferred:  "Inferred",
	EvLog:       "Log",
	EvCommunity: "Community data",
	EvRule:      "Custom rule",
	EvCorpus:    "Shared logs",
}

// Evidence is the chip on an item: its kind in words and the concrete source
// ("About.xml modDependencies", "log:E3 · Oct 19 21:04").
type Evidence struct {
	Cutoff string `json:"cutoff,omitempty"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Source string `json:"source,omitempty"`
}

func evidence(kind, source string) *Evidence {
	return &Evidence{Kind: kind, Label: T(evidenceLabels[kind]), Source: source}
}

// withCutoff labels a shared-logs chip with the month its data covers up to. The month comes
// with the finding (app corpusRef: "log corpus to 2026-10"), from its own environment's
// corpus data, never from a process-wide choice.
func withCutoff(e *Evidence, p *app.Problem) *Evidence {
	for _, ev := range p.Evidence {
		if c, ok := strings.CutPrefix(ev.Ref, "log corpus to "); ok {
			return cutoffChip(e, c)
		}
	}
	return e
}

// cutoffChip adds the month a shared-logs chip's data covers up to ("" leaves it as is).
func cutoffChip(e *Evidence, month string) *Evidence {
	if month != "" {
		e.Cutoff = month
		e.Label = Tf("%s (up to %s)", e.Label, month)
	}
	return e
}

// evidenceKind is the kind of a finding's first evidence, else def.
func evidenceKind(p *app.Problem, def string) string {
	for _, e := range p.Evidence {
		switch e.Source {
		case finding.Declared:
			return EvDeclared
		case finding.Inferred:
			return EvInferred
		case finding.Log:
			return EvLog
		case finding.Community:
			return EvCommunity
		case finding.User:
			return EvRule
		}
	}
	return def
}

var (
	fileLineRe = regexp.MustCompile(`^(\S+:\d+)\s`)
	parentRe   = regexp.MustCompile(`^\S+ (\S+) inherits ParentName="([^"]+)"`)
	orderEvRe  = regexp.MustCompile(`^decl \S+ About\.xml (\S+) `)
)

// evidenceFor is the chip of a finding the list's sections show.
func evidenceFor(p *app.Problem) *Evidence {
	switch p.Code {
	case "dep.missing", "dep.inactive":
		return evidence(EvDeclared, T("About.xml modDependencies"))
	case "incompat.active":
		return evidence(EvDeclared, T("About.xml incompatibleWith"))
	case app.CodeIncompatBridged:
		return evidence(EvDeclared, T("About.xml incompatibleWith, and the About.xml of the mod that names both"))
	case "order.violated":
		kind := evidenceKind(p, EvDeclared)
		switch kind {
		case EvCommunity:
			return evidence(kind, T("Community load-order rules"))
		case EvRule:
			return evidence(kind, T("Load-order rule added by hand"))
		}
		field := "loadAfter"
		if len(p.Evidence) > 0 {
			if m := orderEvRe.FindStringSubmatch(p.Evidence[0].Text); m != nil {
				field = m[1]
			}
		}
		switch field {
		case "modDependencies", "modDependenciesByVersion":
			return evidence(kind, T("About.xml modDependencies"))
		case "loadBefore", "forceLoadBefore":
			return evidence(kind, T("The author's requirement to load before another mod"))
		default:
			return evidence(kind, T("The author's requirement to load after another mod"))
		}
	case "order.cycle":
		return evidence(EvDeclared, T("The mods' load-order requirements"))
	case "official.order":
		return evidence(EvInferred, T("The game loads Core and the DLCs first"))
	case app.CodeCoreMissing:
		return evidence(EvInferred, T("The game needs Core in the list"))
	case "pkg.duplicate-active":
		return evidence(EvInferred, T("Two folders have the same package ID"))
	case "entry.missing":
		return evidence(EvInferred, T("No mod folder has this package ID"))
	case "mod.replaced":
		return evidence(EvCommunity, T("The community's replacement list"))
	case "mod.unloadable":
		// where the cause comes from (whyNotLoadable's claim, GitHub #59)
		switch c := p.Claim; {
		case strings.Contains(c, "residue (unconfirmed)"):
			return evidence(EvInferred, T("Steam's Workshop manifest"))
		case strings.Contains(c, "residue:"):
			return evidence(EvInferred, T("Steam says it is not subscribed"))
		case strings.Contains(c, "pkg.duplicate-installed"):
			return evidence(EvInferred, T("Two folders have the same package ID"))
		case strings.Contains(c, "About.xml was renamed"):
			return evidence(EvInferred, T("About.xml is renamed to About.xml.disabled"))
		}
		return evidence(EvInferred, T("RimArcho read its folder"))
	case "patch.no-match":
		src := T("A patch matched nothing")
		if m := fileLineRe.FindStringSubmatch(p.Claim); m != nil {
			src = Tf("Patch %s matched nothing", m[1])
		}
		return evidence(EvInferred, src)
	case "def.parent-missing":
		src := T("Inherited definition missing")
		if m := parentRe.FindStringSubmatch(p.Claim); m != nil {
			src = Tf("%s cannot load: its base content %s is missing", m[1], m[2])
		}
		return evidence(EvInferred, src)
	case "mod.pinned":
		return evidence(EvInferred, T("The Workshop copy changed after the backup version was made"))
	case "mod.hidden-residue":
		return evidence(EvInferred, T("About.xml.disabled, and no longer subscribed"))
	case "mod.hidden":
		return evidence(EvInferred, T("About.xml is renamed to About.xml.disabled"))
	case "texture.stale":
		return evidence(EvInferred, T("The mod's files changed after RimArcho wrote its DDS"))
	case "dep.observed-missing", "combo.known-bad", "mod.known-error":
		return corpusEvidence(p)
	}
	return nil
}

// The log corpus's counts (internal/app/known.go), for the chip's source.
var (
	corpusPrereqRe  = regexp.MustCompile(`^log corpus: (\d+) of (\d+) shared logs with `)
	corpusPairRe    = regexp.MustCompile(`^log corpus: with \S+ and \S+ (\d+) of (\d+) shared logs .*; with \S+ alone (\d+) of (\d+)`)
	corpusVersionRe = regexp.MustCompile(`^log corpus: \S+ (\S+) in (\d+) of (\d+) shared logs .*; other versions (\d+) of (\d+)`)
	corpusOwnRe     = regexp.MustCompile(`^log corpus: (\d+) of (\d+) shared logs that enable `)
)

// corpusEvidence is the community logs chip: what share of the shared logs showed the error.
func corpusEvidence(p *app.Problem) *Evidence { return withCutoff(corpusShare(p), p) }

func corpusShare(p *app.Problem) *Evidence {
	share := func(a, b string) string {
		x, y := atoi(a), atoi(b)
		if y == 0 {
			return a + "/" + b
		}
		return Tf("%d of %d (%d%%)", x, y, (100*x+y/2)/y)
	}
	for _, e := range p.Evidence {
		if m := corpusPairRe.FindStringSubmatch(e.Text); m != nil {
			return evidence(EvCorpus, Tf("Errors with both in %s of shared logs · alone in %s", share(m[1], m[2]), share(m[3], m[4])))
		}
		if m := corpusVersionRe.FindStringSubmatch(e.Text); m != nil {
			return evidence(EvCorpus, Tf("Version %s errors in %s of shared logs, other versions in %s", m[1], share(m[2], m[3]), share(m[4], m[5])))
		}
		if m := corpusPrereqRe.FindStringSubmatch(e.Text); m != nil {
			return evidence(EvCorpus, Tf("Errors without it in %s of shared logs", share(m[1], m[2])))
		}
		if m := corpusOwnRe.FindStringSubmatch(e.Text); m != nil {
			return evidence(EvCorpus, Tf("Errors in %s of shared logs that enable it", share(m[1], m[2])))
		}
	}
	return evidence(EvCorpus, T("Seen in shared logs"))
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}

var (
	logIDRe = regexp.MustCompile(`^log:(\S+) x\d+:`)
	// a file the companion log tied to the error (06 §7): "log file (ArchoMonitor.log): Defs/X.xml"
	companionFileRe = regexp.MustCompile(`log file \(([^)]+\.log)\): (\S+)`)
)

// companionChips are the files the companion log names in evidence texts, as
// "file Defs/X.xml  ArchoMonitor.log": the mod's file labelled as one, then the log that
// named it; two spaces part facts (16 §7.3, the GUI shows them as a gap).
func companionChips(texts []string) []string {
	var out []string
	for _, t := range texts {
		if m := companionFileRe.FindStringSubmatch(t); m != nil {
			c := Tf("File %s", m[2]) + "  " + m[1]
			dup := false
			for _, o := range out {
				dup = dup || o == c
			}
			if !dup {
				out = append(out, c)
			}
		}
	}
	return out
}

// logEvidence: the clusters of a mod's errors in the last log and when it was written; a
// file from the companion log when it names one (06 §7).
func logEvidence(ps []*app.Problem, when string) *Evidence {
	var ids, texts []string
	for _, p := range ps {
		if m := logIDRe.FindStringSubmatch(p.Claim); m != nil {
			ids = append(ids, "log:"+m[1])
		}
		for _, e := range p.Evidence {
			texts = append(texts, e.Text)
		}
	}
	src := "Player.log"
	if len(ids) > 0 {
		src = Tf("Player.log · %d error groups", len(ids))
	}
	switch files := companionChips(texts); {
	case len(files) == 1:
		src = files[0]
	case len(files) > 1:
		// "file a.xml, and 1 more  ArchoMonitor.log"
		f, log, _ := strings.Cut(files[0], "  ")
		src = Tf("%s and %d more", f, len(files)-1) + "  " + log
	}
	if when != "" {
		src += "  " + when
	}
	return evidence(EvLog, src)
}
