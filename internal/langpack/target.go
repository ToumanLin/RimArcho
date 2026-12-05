package langpack

import (
	"slices"
	"strings"
	"unicode"
)

// Candidate is a linked Mod a pack may translate: its packageId and names.
type Candidate struct {
	PackageID string
	Names     []string
}

// Targets splits a pack's linked candidates into the Mods it translates (targets: the name
// matches, study §3.2) and the others it links ("also": frameworks, other Mods it covers).
// When several names match, those matching fully win, else those matching best: a pack for
// "Vanilla Traits Expanded" also shares two words of three with "Vanilla Expanded
// Framework". With no name matching, the candidates its conditional language folders name
// (pack.Cond) are its targets: a collection pack is named after no one Mod. Candidates are in
// link order.
func Targets(pack Mod, cands []Candidate) (targets, also []string) {
	own := packWords(pack)
	score := make([]float64, len(cands))
	best := 0.0
	for i, c := range cands {
		score[i] = nameMatch(own, pack, c)
		best = max(best, score[i])
	}
	byCond := best < MatchShare
	for i, c := range cands {
		if score[i] >= MatchShare && (score[i] >= 1 || score[i] == best) || byCond && slices.Contains(pack.Cond, c.PackageID) {
			targets = append(targets, c.PackageID)
		} else {
			also = append(also, c.PackageID)
		}
	}
	return targets, also
}

// MatchShare is the share of a target's significant words the pack's names must hold.
const MatchShare = 0.6

// packWords are the significant words of all of a pack's names.
func packWords(pack Mod) map[string]bool {
	out := map[string]bool{}
	for _, n := range pack.Names {
		for _, w := range significant(n) {
			out[w] = true
		}
	}
	return out
}

// nameMatch is the share of one of the candidate's names' significant words that are in the
// pack's names (the best name), or 1 when the candidate's name, run together, is in the
// pack's packageId or a name run together ("rwzh.chinesepack.vanillatraitsexpanded" for
// "Vanilla Traits Expanded").
func nameMatch(own map[string]bool, pack Mod, c Candidate) float64 {
	glued := []string{strings.ReplaceAll(pack.PackageID, "_", "")}
	for _, n := range pack.Names {
		glued = append(glued, strings.Join(significant(n), ""))
	}
	best := 0.0
	for _, n := range c.Names {
		ws := significant(n)
		if len(ws) == 0 {
			continue
		}
		if whole := strings.Join(ws, ""); len(whole) >= 6 {
			for _, g := range glued {
				if strings.Contains(g, whole) {
					return 1
				}
			}
		}
		hit := 0
		for _, w := range ws {
			if own[w] {
				hit++
			}
		}
		best = max(best, float64(hit)/float64(len(ws)))
	}
	return best
}

// significant are a name's words without bracketed tags, version tags, language and
// translation words and stop words, lower case.
func significant(name string) []string {
	low := strings.ToLower(stripBrackets(name))
	for _, w := range words {
		for _, s := range w.sub {
			low = strings.ReplaceAll(low, s, " ")
		}
	}
	for _, s := range translationSub {
		low = strings.ReplaceAll(low, s, " ")
	}
	var out []string
	for _, t := range tokens(low) {
		if isVersion(t) || slices.Contains(stopWords, t) || slices.Contains(translationTok, t) || langToken(t) {
			continue
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// langToken: a language's English name or code.
func langToken(t string) bool {
	for _, w := range words {
		if slices.Contains(w.tok, t) {
			return true
		}
	}
	return false
}

// isVersion: a number or a version tag such as "v2", "1", "b18".
func isVersion(t string) bool {
	t = strings.TrimLeft(t, "vb")
	if t == "" {
		return false
	}
	for _, r := range t {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// stripBrackets drops the bracketed parts of a name ("[RH2] Rangers (Chinese)" →
// " Rangers "), unless nothing else is left.
func stripBrackets(name string) string {
	var b strings.Builder
	depth := 0
	for _, r := range name {
		switch r {
		case '[', '(', '\u3010', '\uff08', '{':
			depth++
			b.WriteRune(' ')
			continue
		case ']', ')', '\u3011', '\uff09', '}':
			if depth > 0 {
				depth--
			}
			b.WriteRune(' ')
			continue
		}
		if depth == 0 {
			b.WriteRune(r)
		}
	}
	if strings.TrimSpace(b.String()) == "" {
		return strings.Map(func(r rune) rune {
			if strings.ContainsRune("[]()\u3010\u3011\uff08\uff09{}", r) {
				return ' '
			}
			return r
		}, name)
	}
	return b.String()
}
