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
// fallback more often than a break (docs/research/2026-12-04_dll-api-check.md).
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
		if a.Err != "" || a.Skipped || dirs[a.Instance] == "" {
			continue
		}
		dlls = append(dlls, APIDLL{Instance: a.Instance, File: a.File, Path: filepath.Join(dirs[a.Instance], filepath.FromSlash(a.File))})
	}
	rs, st := CheckAPI(APIInput{Managed: r.in.Managed, DLLs: dlls, Cache: r.in.APIs, Workers: r.in.Workers})
	out.Stats.APIDLLs, out.Stats.APICached, out.Stats.APIFlagged = st.Checked, st.Cached, 0
	fs := apiFindings(r.active, rs, r.in.MM)
	out.Stats.APIFlagged = len(fs)
	out.Findings = append(out.Findings, fs...)
	r.in.progress("api: %d DLLs bound against the game (%d from the cache), %d mods use what is not there", st.Checked, st.Cached, len(fs))
}

// apiFindings: one warning per Mod whose loaded DLLs use a type or member no assembly the
// game loads has (05 §4.3 dll.api-missing).
func apiFindings(active []*Mod, rs []*APIResult, mm string) []*Finding {
	byInst := map[string]*Mod{}
	for _, m := range active {
		byInst[m.Instance] = m
	}
	type hit struct {
		file string
		m    APIMissing
	}
	per := map[string][]hit{}
	var order []string
	for _, r := range rs {
		for _, m := range r.Missing {
			if !apiAreas[m.Area] {
				continue
			}
			if per[r.Instance] == nil {
				order = append(order, r.Instance)
			}
			per[r.Instance] = append(per[r.Instance], hit{r.File, m})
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
	return out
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
