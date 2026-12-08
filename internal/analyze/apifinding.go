package analyze

import (
	"crypto/sha256"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/finding"
)

// apiAreas are the areas dll.api-missing reports: the game's own assemblies (Assembly-CSharp,
// Unity or its stand-in), and other Mods' assemblies. References into the runtime's own
// libraries ("system") are left out: there a missing member is a library's guarded
// fallback more often than a break. A hand check of the 39 references flagged on 1.6.4871
// and 1.7.5028 (2026-12-04) found all 36 in game and Mod assemblies really missing; the 3
// in "system" were 1.7's lenient private-field binding (LaxPrivateFieldNames, not modelled)
// and System.Drawing, unproven either way.
var apiAreas = map[string]bool{"game": true, "unity": true, "mod": true, "other": true}

// apiEvidenceMax is how many references one finding names in its evidence.
const apiEvidenceMax = 20

// checkAPI binds the enabled Mods' loaded DLLs against the game and each other (05 §5.3
// "Missing game API") and adds a dll.api-missing finding per Mod.
func (r *run) checkAPI() {
	out := r.out
	if r.in.Managed == "" {
		return
	}
	dirs := map[string]string{}
	for _, m := range r.active {
		dirs[m.Instance] = m.Dir
	}
	var dlls []APIDLL
	for _, a := range out.Assemblies {
		if a.Err != "" || dirs[a.Instance] == "" {
			continue
		}
		// known libraries (harmony.DefaultSkip: 0Harmony, HugsLib …) are not checked, but the
		// game loads them like any DLL: they stay providers, and a skipped first copy is the
		// copy every Mod gets
		dlls = append(dlls, APIDLL{Instance: a.Instance, File: a.File, Path: filepath.Join(dirs[a.Instance], filepath.FromSlash(a.File)), Sum: a.Sum, NoCheck: a.Skipped})
	}
	rt := ReadAPIRuntime(r.in.Managed)
	rs, st := CheckAPI(APIInput{Managed: r.in.Managed, Runtime: &rt, DLLs: dlls, Cache: r.in.APIs, Workers: r.in.Workers})
	out.Stats.APIDLLs, out.Stats.APICached, out.Stats.APIFlagged = st.Checked, st.Cached, 0
	fs := apiFindings(r.active, rs, r.in.MM, builtInMods(out.Assemblies, dirs, rt))
	out.Stats.APIFlagged = len(fs)
	out.Findings = append(out.Findings, fs...)
	r.in.progress("api: %d DLLs bound against the game (%d from the cache), %d mods use what is not there", st.Checked, st.Cached, len(fs))
}

// builtInMods are the enabled Mods the game has built in: the runtime redirects their own
// assemblies to one of its own (1.7: Prepatcher's to RimWorldWaylith.PrepatcherCompat), and
// what is left are known libraries they bundle, such as an older 0Harmony.
func builtInMods(as []*AssemblyFacts, dirs map[string]string, rt APIRuntime) map[string]bool {
	redirected, other := map[string]int{}, map[string]bool{}
	for _, a := range as {
		if dirs[a.Instance] == "" {
			continue
		}
		name := strings.TrimSuffix(path.Base(a.File), path.Ext(a.File))
		switch {
		case !strings.EqualFold(rt.Redirect(name), name):
			redirected[a.Instance]++
		case !a.Skipped:
			other[a.Instance] = true
		}
	}
	out := map[string]bool{}
	for inst, n := range redirected {
		if n > 0 && !other[inst] {
			out[inst] = true
		}
	}
	return out
}

// apiFindings: one warning per Mod whose loaded DLLs use a type or member no assembly the
// game loads has (05 §4.3 dll.api-missing). builtIn: Mods the game has built in (builtInMods).
func apiFindings(active []*Mod, rs []*APIResult, mm string, builtIn map[string]bool) []*Finding {
	byInst := map[string]*Mod{}
	for _, m := range active {
		byInst[m.Instance] = m
	}
	per := map[string][]apiHit{}
	var order []string
	type orderHit struct {
		inst, scope, from, newer string
		hs                       []apiHit
	}
	byOrder := map[string]*orderHit{}
	var orders []string
	for _, r := range rs {
		for _, m := range r.Missing {
			if !apiAreas[m.Area] {
				continue
			}
			if m.Newer != "" && m.From != "" {
				// a later Mod's copy of the assembly has it: the load order is the cause
				k := r.Instance + "|" + strings.ToLower(m.Scope)
				if byOrder[k] == nil {
					byOrder[k] = &orderHit{inst: r.Instance, scope: m.Scope, from: m.From, newer: m.Newer}
					orders = append(orders, k)
				}
				byOrder[k].hs = append(byOrder[k].hs, apiHit{r.File, m})
				continue
			}
			if per[r.Instance] == nil {
				order = append(order, r.Instance)
			}
			per[r.Instance] = append(per[r.Instance], apiHit{r.File, m})
		}
	}
	var out []*Finding
	for _, inst := range order {
		hs := per[inst]
		sort.SliceStable(hs, func(i, j int) bool {
			if hs[i].file != hs[j].file {
				return hs[i].file < hs[j].file
			}
			return hs[i].m.Ref < hs[j].m.Ref
		})
		subjects := []string{finding.Inst(inst)}
		seenSubj := map[string]bool{inst: true}
		files := map[string]bool{}
		var refs, names, evs []string
		var ev []finding.Evidence
		types := 0
		for _, h := range hs {
			files[h.file] = true
			refs = append(refs, h.file+"|"+h.m.Kind+"|"+h.m.Ref)
			if h.m.Kind == "type" {
				types++
			}
			if len(names) < 3 {
				names = append(names, apiShort(h.m.Ref))
			}
			if len(ev) >= apiEvidenceMax {
				continue
			}
			where := h.m.Scope + " (the game)"
			refTok := ""
			if h.m.From != "" {
				refTok = finding.Inst(h.m.From)
				where = h.m.Scope + " of " + refTok
				if !seenSubj[h.m.From] {
					seenSubj[h.m.From] = true
					subjects = append(subjects, refTok)
				}
			}
			text := fmt.Sprintf("%s: %s %s is not in %s", path.Base(h.file), apiKindWord(h.m.Kind), h.m.Ref, where)
			if len(h.m.Users) > 0 {
				text += "; used by " + strings.Join(h.m.Users, ", ")
			}
			ev = append(ev, finding.Evidence{Source: finding.Inferred, Ref: refTok, Text: text})
		}
		if len(hs) > len(ev) {
			ev = append(ev, finding.Evidence{Source: finding.Inferred, Text: fmt.Sprintf("+%d more", len(hs)-len(ev))})
		}
		for f := range files {
			evs = append(evs, f)
		}
		sort.Strings(evs)
		sum := sha256.Sum256([]byte(strings.Join(refs, "\n")))
		what := fmt.Sprintf("%d types and members", len(hs))
		if len(hs) == 1 {
			what = "a member"
			if types == 1 {
				what = "a type"
			}
		}
		list := strings.Join(names, ", ")
		if len(hs) > len(names) {
			list += fmt.Sprintf(" +%d more", len(hs)-len(names))
		}
		claim := fmt.Sprintf("%s uses %s that the game (%s) and the enabled mods do not have (%s): the game throws TypeLoadException or MissingMethodException when that code runs",
			strings.Join(evs, ", "), what, mm, list)
		out = append(out, &Finding{Code: "dll.api-missing", Layer: "harmony", Severity: finding.Warning, Confidence: finding.Likely,
			Key:      strings.ToLower(strings.Join(evs, ",")) + "|" + fmt.Sprintf("%x", sum[:4]),
			Subjects: subjects, Claim: claim, Evidence: ev,
			Suggestions: []string{"archo mod " + finding.Inst(inst)}})
	}
	for _, k := range orders {
		o := byOrder[k]
		if builtIn[o.from] {
			out = append(out, apiBuiltInFinding(o.inst, o.scope, o.from, o.newer, o.hs, mm))
			continue
		}
		out = append(out, apiOrderFinding(o.inst, o.scope, o.from, o.newer, o.hs, mm))
	}
	return out
}

type apiHit struct {
	file string
	m    APIMissing
}

// apiOrderFinding: inst's DLL needs what the copy of assembly scope that loads first (from
// Mod from) lacks, and a later Mod's copy (newer) has (05 §4.3 dll.api-order). The game
// keeps the first copy of an assembly name it loads; loading newer first, or an update of
// from, fixes it. Not inst's fault: no disable.
func apiOrderFinding(inst, scope, from, newer string, hs []apiHit, mm string) *Finding {
	var refs, names []string
	var ev []finding.Evidence
	for _, h := range hs {
		refs = append(refs, h.file+"|"+h.m.Kind+"|"+h.m.Ref)
		if len(names) < 3 {
			names = append(names, apiShort(h.m.Ref))
		}
		if len(ev) < apiEvidenceMax {
			text := fmt.Sprintf("%s: %s %s is not in the %s of %s, which loads first; the %s of %s has it",
				path.Base(h.file), apiKindWord(h.m.Kind), h.m.Ref, scope, finding.Inst(from), scope, finding.Inst(newer))
			if len(h.m.Users) > 0 {
				text += "; used by " + strings.Join(h.m.Users, ", ")
			}
			ev = append(ev, finding.Evidence{Source: finding.Inferred, Ref: finding.Inst(from), Text: text})
		}
	}
	if len(hs) > len(ev) {
		ev = append(ev, finding.Evidence{Source: finding.Inferred, Text: fmt.Sprintf("+%d more", len(hs)-len(ev))})
	}
	sort.Strings(refs)
	sum := sha256.Sum256([]byte(strings.Join(refs, "\n")))
	list := strings.Join(names, ", ")
	if len(hs) > len(names) {
		list += fmt.Sprintf(" +%d more", len(hs)-len(names))
	}
	// Mono (1.6 and before) keeps the first copy of an assembly name; whether the 1.7 runtime
	// (Waylith, .NET 10 CoreCLR, IsolatedLoadsResolveByName) does the same is not shown:
	// the 1.7 logs seen with two copies of 0MultiplayerAPI had no Multiplayer enabled, so
	// they cannot tell first-wins from newest-wins (a 1.7 run with Dubs Bad Hygiene listed
	// before Multiplayer would settle it). Possible there
	conf := finding.Likely
	if !apiMonoRuntime(mm) {
		conf = finding.Possible
	}
	subjects := []string{finding.Inst(inst)}
	if from != inst {
		subjects = append(subjects, finding.Inst(from))
	}
	if newer != inst && newer != from {
		subjects = append(subjects, finding.Inst(newer))
	}
	claim := fmt.Sprintf("%s needs %s from %s that the older copy in %s, which loads first, does not have (%s); the copy in %s has it. Load %s before %s, or update %s",
		finding.Inst(inst), apiWhat(hs), scope, finding.Inst(from), list, finding.Inst(newer), finding.Inst(newer), finding.Inst(from), finding.Inst(from))
	return &Finding{Code: "dll.api-order", Layer: "harmony", Severity: finding.Warning, Confidence: conf,
		Key:      "order|" + strings.ToLower(scope) + "|" + fmt.Sprintf("%x", sum[:4]),
		Subjects: subjects, Claim: claim, Evidence: ev,
		Suggestions: []string{"archo mod " + finding.Inst(from)}}
}

// apiBuiltInFinding: the copy of scope that loads first comes with from, a Mod the game has
// built in (builtInMods): its own code no longer runs, only the older library it bundles
// does, and that breaks inst. The fix is disabling from, not the order: from asks to load
// first (05 §4.3 dll.built-in-mod).
func apiBuiltInFinding(inst, scope, from, newer string, hs []apiHit, mm string) *Finding {
	f := apiOrderFinding(inst, scope, from, newer, hs, mm)
	var names []string
	for _, h := range hs {
		if len(names) < 3 {
			names = append(names, apiShort(h.m.Ref))
		}
	}
	list := strings.Join(names, ", ")
	if len(hs) > len(names) {
		list += fmt.Sprintf(" +%d more", len(hs)-len(names))
	}
	return &Finding{Code: "dll.built-in-mod", Layer: f.Layer, Severity: finding.Warning, Confidence: f.Confidence,
		Key:      "builtin|" + strings.TrimPrefix(f.Key, "order|"),
		Subjects: []string{finding.Inst(from), finding.Inst(inst)},
		Claim: fmt.Sprintf("RimWorld %s has %s built in and runs its own code instead, but the older %s that %s bundles still loads first: %s needs %s from %s that it does not have (%s). Disable %s on %s",
			mm, finding.Inst(from), scope, finding.Inst(from), finding.Inst(inst), apiWhat(hs), scope, list, finding.Inst(from), mm),
		Evidence: f.Evidence, Suggestions: []string{"archo disable " + finding.Inst(from)}}
}

// apiMonoRuntime: the game version runs on Mono (before 1.7's .NET runtime).
func apiMonoRuntime(mm string) bool {
	var a, b int
	if _, err := fmt.Sscanf(mm, "%d.%d", &a, &b); err != nil {
		return false
	}
	return a < 1 || a == 1 && b < 7
}

func apiWhat(hs []apiHit) string {
	if len(hs) != 1 {
		return fmt.Sprintf("%d types and members", len(hs))
	}
	if hs[0].m.Kind == "type" {
		return "a type"
	}
	return "a member"
}

func apiKindWord(k string) string {
	if k == "type" {
		return "type"
	}
	return "member"
}

// apiShort is a reference without its namespaces, for a claim: Verse.DamageInfo::.ctor(…)
// reads DamageInfo..ctor(…).
func apiShort(ref string) string {
	owner, member, ok := strings.Cut(ref, "::")
	if i := strings.LastIndexByte(owner, '.'); i >= 0 {
		owner = owner[i+1:]
	}
	if !ok {
		return owner
	}
	if i := strings.IndexByte(member, '('); i >= 0 && i+1 < len(member) && member[i+1] != ')' {
		member = member[:i] + "(…)"
	}
	return owner + "." + member
}
