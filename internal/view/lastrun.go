package view

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// Last-run summaries use the observed class, never a phase inferred from that class.
var logKindWords = map[string]string{
	"texture-missing": "missing textures or sounds",
	"material":        "material errors",
	"xref-missing":    "missing references",
	"xml-load":        "Content loading errors",
	"patch-failed":    "Failed patches",
	"save-load":       "save data errors",
	"game-error":      "Game errors naming mod code",
	"exception":       "exceptions",
	"harmony-stack":   "Errors in patched methods",
}

// logKindMeans is what a kind of error costs the player, in a few words: the last-run
// block says it under each Mod (16 §2.4), so the player need not read the log to know
// whether the errors matter.
var logKindMeans = map[string]string{
	"texture-missing": "Pictures or sounds are missing: it looks wrong, but plays",
	"material":        "Drawing errors: some things may look wrong",
	"xref-missing":    "It refers to things that are not there: that content is left out",
	"xml-load":        "Some of its content failed to load and is not in the game",
	"patch-failed":    "Some of its changes did not take effect",
	"save-load":       "The save has things the game could not load: they are gone after the next save",
	"game-error":      "The game reported errors in its code: a feature may not work",
	"exception":       "Its code failed: a feature may not work",
	"harmony-stack":   "A method it changes failed: the cause is this mod or another one changing the same method",
}

// logSampleRe takes the message out of a log problem's claim, "log:<id> x<n>: <message> [phases]".
var logSampleRe = regexp.MustCompile(`^log:\S+ x\d+: (.*?)(?: \[[a-z]+ x\d+(?:, [a-z]+ x\d+)*\])?$`)

// logSample is the first line of a log problem's message, cut to n runes.
func logSample(claim string, n int) string {
	claim, _, _ = strings.Cut(claim, "\n")
	m := logSampleRe.FindStringSubmatch(strings.TrimSpace(claim))
	if m == nil {
		return ""
	}
	// the game's "[Mod name] " tag repeats the row's name
	msg := strings.TrimSpace(m[1])
	if i := strings.Index(msg, "] "); strings.HasPrefix(msg, "[") && i > 0 && i < 80 {
		msg = strings.TrimSpace(msg[i+2:])
	}
	r := []rune(msg)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}

var logResourceRe = regexp.MustCompile(`(?:at|Texture2D at) ['"]([^'"\r\n]+)['"]`)

func lastRunNeed(name string, ps []*app.Problem, when string, attributed bool) Need {
	type kind struct {
		code     string
		n        int
		example  string
		textures bool
	}
	byKind := map[string]*kind{}
	errs, warns, uncertain := 0, 0, false
	errKinds := map[string]int{}
	sample, sampleN, fix := "", 0, ""
	for _, p := range ps {
		n := logCount(p)
		if p.Severity == finding.Error {
			if pkg := logs.MissingPackage(p.Claim); pkg != "" && fix == "" {
				fix = installPackage(pkg)
			}
			errs += n
			errKinds[strings.TrimPrefix(p.Code, "log.")] += n
			if n > sampleN {
				if s := logSample(p.Claim, 120); s != "" {
					sample, sampleN = s, n
				}
			}
		} else {
			warns += n
		}
		uncertain = uncertain || p.Confidence == finding.Possible
		code := strings.TrimPrefix(p.Code, "log.")
		k := byKind[code]
		if k == nil {
			k = &kind{code: code, textures: true}
			byKind[code] = k
		}
		k.n += n
		k.textures = k.textures && (strings.Contains(p.Claim, "Texture2D") || strings.Contains(p.Claim, "textures at"))
		if code == "texture-missing" && k.example == "" {
			if m := logResourceRe.FindStringSubmatch(p.Claim); m != nil {
				k.example = m[1]
			}
		}
	}
	counts := []string{}
	if errs == 1 {
		counts = append(counts, T("1 error"))
	} else if errs > 1 {
		counts = append(counts, Tf("%d errors", errs))
	}
	if warns == 1 {
		counts = append(counts, T("1 warning"))
	} else if warns > 1 {
		counts = append(counts, Tf("%d warnings", warns))
	}
	title := name + " — " + strings.Join(counts, T(", "))
	ks := make([]*kind, 0, len(byKind))
	for _, k := range byKind {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool {
		if ks[i].n != ks[j].n {
			return ks[i].n > ks[j].n
		}
		return ks[i].code < ks[j].code
	})
	var parts []string
	kinds := &CountBar{}
	for i, k := range ks {
		if i == 2 {
			n := 0
			for _, rest := range ks[i:] {
				n += rest.n
			}
			parts = append(parts, Tf("%d other messages", n))
			kinds.Parts = append(kinds.Parts, BarCount{Kind: "other", N: n})
			kinds.N += n
			break
		}
		kinds.Parts = append(kinds.Parts, BarCount{Kind: k.code, N: k.n})
		kinds.N += k.n
		word := logKindWords[k.code]
		if k.code == "texture-missing" && k.textures {
			word = "missing textures"
		}
		if word == "" {
			word = "other log errors"
		}
		part := T(word)
		if len(ks) > 1 {
			part = Tf("%s ×%d", part, k.n)
		}
		if k.example != "" {
			part = Tf("%s (%s)", part, k.example)
		}
		if len(parts) > 0 {
			part = Fragment(part) // mid-line after "; " (GitHub #78)
		}
		parts = append(parts, part)
	}
	why := strings.Join(parts, T("; "))
	if attributed && uncertain {
		why += T("; source not confirmed")
	}
	if fix != "" {
		why += T("; ") + Fragment(fix)
	}
	act := Action{Kind: ActGameLog, Key: "enter", Label: T("Open game log")}
	if len(ps) > 0 && ps[0].Log != nil {
		act.LogPath = ps[0].Log.Path
	}
	if attributed {
		if m := logIDRe.FindStringSubmatch(ps[0].Claim); m != nil {
			act.Cluster = m[1]
		}
	}
	ev := logEvidence(ps, when)
	// The title already gives the occurrence kinds; the chip names only the source.
	if strings.HasPrefix(ev.Source, "Player.log") {
		ev.Source = filepath.Base(act.LogPath)
		if ev.Source == "." {
			ev.Source = "Player.log"
		}
		if when != "" {
			ev.Source += "  " + when
		}
	}
	kinds.Text = why
	return Need{Group: GroupLastRun, Title: title, Text: title + T(": ") + Fragment(why), Why: why, Evidence: ev,
		Counted: true, Errors: errs, Status: StatusLog, Actions: []Action{act}, Counts: kinds,
		runKinds: errKinds, runSample: sample, runSampleN: sampleN, runFix: fix, runWarns: warns}
}

// installPackage says to install the system package a crash's missing library comes in
// (logs.MissingPackage): Can it run's item, the last-run block and the Launch page say it.
func installPackage(pkg string) string {
	return Tf("Install the system package %s, for example: sudo apt install %s", pkg, pkg)
}

// CountBar is a count drawn as a bar (16 §7 principle 9): N in all, split into Parts by
// kind, largest first. Text is the sentence it stands for, its accessible name and tooltip.
// The GUI scales the bars of one list to its largest.
type CountBar struct {
	N     int        `json:"n"`
	Parts []BarCount `json:"parts"`
	Text  string     `json:"text"`
}

type BarCount struct {
	Kind string `json:"kind"`
	N    int    `json:"n"`
}
