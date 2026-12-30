package view

import (
	"slices"
	"sort"
	"strings"
	"unicode"
)

// The command palette (16 §3.5): commands (by their name in the interface language, English
// name or ID), the window's places (places.go), mods and the other environments. What the
// program has comes before Mods. Ranking: prefix > substring > word starts >
// word starts with typos > subsequence > description; ties go to commands, then mods, then
// environments, then the shorter name.

// Command is one palette command; each interface maps the ID to what it does.
type Command struct {
	ID   string `json:"id"`
	Key  string `json:"-"`
	En   string `json:"alias"`
	Desc string `json:"desc"` // the TUI key and a few words, matched last
}

// Name is the command's name in the interface language.
func (c Command) Name() string {
	if lang := Lang(); lang != "en" {
		if name := localeExtra(lang, c.Key); name != c.Key {
			return name
		}
	}
	return c.En
}

// Commands of the main screen.
var Commands = []Command{
	{"sort", "@palette.sort", "Sort", "S"},
	{"save", "@palette.save", "Save", "w save ModsConfig.xml"},
	{"launch", "@palette.launch", "Launch", "L RimWorld"},
	{"group-topics", "@palette.group-topics", "Group by topic", ""},
	{"preview-sort", "@palette.preview-sort", "Preview the sort", "S dry run"},
	{"preview-save", "@palette.preview-save", "Preview saving", "w dry run ModsConfig.xml"},
	{"preview-launch", "@palette.preview-launch", "Preview the launch", "L dry run"},
	{"undo", "@palette.undo", "Undo", "u"},
	{"redo", "@palette.redo", "Redo", "ctrl+r"},
	{"needs", "@palette.needs", "Diagnostics", "@ shift+2 problems needs attention"},
	{"changes", "@palette.changes", "Updates", "c subscriptions updates history"},
	{"library", "@palette.library", "Mod library", "all mods, copies, sizes, filter, clean up"},
	{"subscribe", "@palette.subscribe", "Add a subscription", "+ Git repository download page LoversLab Workshop SteamCMD"},
	{"rescan", "@palette.rescan", "Rescan", "R scan"},
	{"analyze", "@palette.analyze", "Check again", "A analyze check the files again"},
	{"log", "@palette.log", "Game log", "l Player.log choose a log"},
	{"env", "@palette.env", "Switch Game Config", "E env environment Game Config"},
	{"plans", "@palette.plans", "Lists", "P switch, new, rename, delete a list"},
	{"new-plan", "@palette.new-plan", "New list", "+ list copy import"},
	{"restore-all", "@palette.restore-all", "Put all back", "T staging"},
	{"stage-all", "@palette.stage-all", "Stage everything enabled", "T in the window"},
	{"import", "@palette.import", "Import a list", "i RimSort RimCrow .rml share code collection"},
	{"export", "@palette.export", "Export the list", "e RimArcho RimSort RimCrow .rml share code"},
	{"filter", "@palette.filter", "Filter", "/ search"},
	{"search-split", "@palette.search-split", "Search in: shared / 1 Disabled / 2 Enabled", "alt+/ Disabled Enabled both shared one list"},
	{"details", "@palette.details", "Details", "enter"},
	{"tech", "@palette.tech", "Technical information", "i"},
	{"tags", "@palette.tags", "Tags", "g"},
	{"packs", "@palette.packs", "Packs", "build, play"},
	{"settings", "@palette.settings", "Settings", "paths, language, data, caches"},
	{"cli", "@palette.cli", "Command line", ": archo"},
	{"update", "@palette.update", "Update RimArcho", "new version release notes install upgrade"},
	{"feedback", "@palette.feedback", "Feedback", "GitHub issue report a bug suggestion"},
	{"uninstall", "@palette.uninstall", "Uninstall RimArcho", "remove what RimArcho put on this machine"},
	{"textures", "@palette.textures", "Texture optimisation", "Convert mods' PNG textures to DDS"},
	{"search-files", "@palette.search-files", "Search files", "grep rg Def patch C# source decompile"},
	{"mod-settings", "@palette.mod-settings", "Mod options", "Mod options configuration Config window values"},
	{"rules", "@palette.rules", "Load-order rules", "r rule after before incompatible top bottom"},
	{"tasks", "@palette.tasks", "Background tasks", "ctrl+j running waiting failed queue"},
	{"help", "@palette.help", "Help", "?"},
	{"quit", "@palette.quit", "Quit", "q"},
}

// Palette entry kinds, in tie order. A plan entry switches to that plan (its ID is
// the plan's). A part is a place on the page the palette was opened on (a numbered area,
// such as a Settings group): the interface that asks names them, and choosing one goes there.
const (
	PalCommand = iota
	PalMod
	PalEnv
	PalPlan
	PalPart
	PalPlace // a page, section or setting (places.go)
)

// pageCommands are each page's own commands, most used first (16 §3.5): the palette
// suggests them before the rest when opened there. Pages are named as for `?`
// (KeyHelp): EditorPage, LibraryPage and the others' names.
var pageCommands = map[string][]string{
	EditorPage:     {"sort", "save", "launch", "undo", "redo", "filter", "search-split", "rules", "import", "export", "group-topics", "preview-sort", "preview-save", "preview-launch", "stage-all", "restore-all", "tags", "details"},
	"home":         {"launch", "preview-launch", "needs", "plans", "env", "log"},
	"needs":        {"analyze", "rescan", "undo", "sort", "log", "launch"},
	LibraryPage:    {"rescan", "filter", "changes", "subscribe", "search-files", "textures", "tags", "details", "analyze"},
	ChangesPage:    {"subscribe", "rescan", "library"},
	SubscribePage:  {"changes", "library", "rescan"},
	PageSearch:     {"library", "rescan"},
	RulesPage:      {"sort", "preview-sort", "undo", "redo"},
	"textures":     {"rescan", "library"},
	"log":          {"analyze", "needs", "rescan"},
	"env":          {"env", "rescan", "analyze"},
	"plans":        {"new-plan", "import", "export", "plans"},
	"plan-import":  {"new-plan", "plans"},
	"plan-export":  {"plans", "packs"},
	PackPages:      {"launch", "export"},
	BuildPageID:    {"packs", "export"},
	"settings":     {"update", "env", "feedback", "uninstall"},
	"mod-settings": {"sort", "save", "launch"},
	"saves":        {"launch", "log"},
	"review":       {"launch", "log"},
	"tasks":        {"rescan", "analyze"},
	"feedback":     {"log", "needs"},
	"full":         {"details", "tags", "tech"},
	"uninstall":    {"settings"},
}

// PageCommands are the IDs of a page's own commands, in the order the palette suggests
// them; none for an unknown page.
func PageCommands(page string) []string { return pageCommands[page] }

// PalEntry is one palette candidate.
type PalEntry struct {
	Kind  int    `json:"kind"`
	ID    string `json:"id"` // command id, environment name or instance id
	Name  string `json:"name"`
	Alias string `json:"alias,omitempty"`
	Match string `json:"-"` // a further name that matches but is not shown: a command's ID
	Desc  string `json:"desc,omitempty"`
	Own   bool   `json:"own,omitempty"` // the page's own command or part (PalRankPage)
	// A place (places.go): where it is ("Settings › Interface"), the page whose icon it wears,
	// and other words that find it.
	Where string   `json:"where,omitempty"`
	Page  string   `json:"page,omitempty"`
	Words []string `json:"-"`
	Score int      `json:"-"`
}

// CommandEntries are the palette entries of Commands, as both interfaces list them: the
// name in the interface language, the English name as the alias, and the command's ID
// (hyphens read as spaces) as a further name, so "subscribe" and "analyze" find their
// commands whatever the names say.
func CommandEntries() []PalEntry {
	out := make([]PalEntry, len(Commands))
	for i, c := range Commands {
		out[i] = PalEntry{Kind: PalCommand, ID: c.ID, Name: c.Name(), Alias: c.En, Match: strings.ReplaceAll(c.ID, "-", " "), Desc: c.Desc}
	}
	return out
}

// PalScore ranks one candidate for q (lower case) against its name, alias and match: 6 prefix
// or suffix, 5 substring, 4 word starts, 3 word starts with typos, 2 subsequence, 1
// description, 0 no match. A suffix counts as a prefix: a Chinese name ends in its head
// noun, the sort query matches both automatic sorting and load-order rules. Word starts:
// every word of q begins a different word of the name, in any order, so "ad cu" finds Add
// Cube and "lib hug" finds HugsLib; a one-word q may also be the initials of neighbouring
// words ("vfe"). A typo at a word start outranks letters scattered in order: with a
// thousand Mods, "sotr" is in order in a hundred long names but meant sort.
func PalScore(q string, e PalEntry) int {
	return newPalQuery(q).score(e)
}

// palQuery is a query split once for scoring many candidates.
type palQuery struct {
	q   string
	qw  [][]rune
	one bool // a single word of letters and digits only: initials may match
}

func newPalQuery(q string) palQuery {
	qw := palWords(q)
	return palQuery{q: q, qw: qw, one: len(qw) == 1 && len(qw[0]) >= 2 && string(qw[0]) == q}
}

func (pq palQuery) score(e PalEntry) int {
	q, qw := pq.q, pq.qw
	if q == "" {
		return 1
	}
	best := 0
	for _, f := range [...]string{e.Name, e.Alias, e.Match} {
		if f == "" || best == 6 {
			continue
		}
		lf := strings.ToLower(f)
		if strings.HasPrefix(lf, q) || strings.HasSuffix(lf, q) {
			best = 6
			continue
		}
		if strings.Contains(lf, q) {
			best = max(best, 5)
			continue
		}
		if best >= 4 {
			continue
		}
		fw := palWords(f)
		switch {
		case wordStarts(qw, fw, false) || pq.one && initials(qw[0], fw):
			best = 4
		case best < 3 && wordStarts(qw, fw, true):
			best = 3
		case best < 2 && Subsequence(q, lf):
			best = 2
		}
	}
	// a place's other words: whole words and their starts, below its own name
	for _, w := range e.Words {
		if best >= 5 {
			break
		}
		lw := strings.ToLower(w)
		if strings.HasPrefix(lw, q) || strings.Contains(lw, q) && (len([]rune(q)) > 2 || q[0] > unicode.MaxASCII) {
			best = 5
		} else if best < 4 && wordStarts(qw, palWords(w), false) {
			best = 4
		}
	}
	// letters scattered in order find a command by a short form; in the long names of Mods
	// and settings they are chance
	if best == 2 && (e.Kind == PalMod || e.Kind == PalPlace) {
		best = 0
	}
	if best == 0 && (strings.Contains(strings.ToLower(e.Desc), q) || wordStarts(qw, palWords(e.Desc), false)) {
		best = 1
	}
	return best
}

// initials reports whether w is the first letters of neighbouring name words: "vfe" in
// Vanilla Factions Expanded, "hl" in HugsLib.
func initials(w []rune, fw [][]rune) bool {
	for i := 0; i+len(w) <= len(fw); i++ {
		ok := true
		for j, r := range w {
			if fw[i+j][0] != r {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// palWords splits s into lower-case words at spaces, punctuation and lower-to-upper case
// changes: "HugsLib" is hugs and lib.
func palWords(s string) [][]rune {
	buf := make([]rune, 0, len(s)) // one backing array; the words are slices of it
	var out [][]rune
	start := 0
	cut := func() {
		if len(buf) > start {
			out = append(out, buf[start:len(buf):len(buf)])
		}
		start = len(buf)
	}
	prevLower := false
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			cut()
			prevLower = false
			continue
		}
		if unicode.IsUpper(r) && prevLower {
			cut()
		}
		prevLower = unicode.IsLower(r)
		buf = append(buf, unicode.ToLower(r))
	}
	cut()
	return out
}

// palTypos is how many typos a query word may hold: none below 4 letters, then one, and
// two from 8 letters on.
func palTypos(n int) int {
	switch {
	case n < 4:
		return 0
	case n < 8:
		return 1
	}
	return 2
}

// wordStarts reports whether each query word begins a different name word. With typos, a
// query word may be palTypos edits (a swap of neighbours is one edit) away from the
// start of its name word.
func wordStarts(qw, fw [][]rune, typos bool) bool {
	if len(qw) == 0 || len(qw) > len(fw) {
		return false
	}
	if typos {
		some := false
		for _, w := range qw {
			some = some || palTypos(len(w)) > 0
		}
		if !some {
			return false // the same as without typos, which already failed
		}
	}
	used := make([]bool, len(fw))
	var assign func(i int) bool
	assign = func(i int) bool {
		if i == len(qw) {
			return true
		}
		for j, f := range fw {
			if used[j] {
				continue
			}
			var ok bool
			if typos {
				ok = prefixDist(qw[i], f, palTypos(len(qw[i])))
			} else {
				ok = len(f) >= len(qw[i]) && slices.Equal(f[:len(qw[i])], qw[i])
			}
			if ok {
				used[j] = true
				if assign(i + 1) {
					return true
				}
				used[j] = false
			}
		}
		return false
	}
	return assign(0)
}

// prefixDist reports whether a is at most k edits (insert, delete, change, or swap two
// neighbours) away from some prefix of b.
func prefixDist(a, b []rune, k int) bool {
	if len(b) > len(a)+k {
		b = b[:len(a)+k]
	}
	m := len(b)
	var stack [3 * 24]int
	rows := stack[:]
	if 3*(m+1) > len(rows) {
		rows = make([]int, 3*(m+1))
	}
	prev2, prev, cur := rows[:m+1], rows[m+1:2*(m+1)], rows[2*(m+1):3*(m+1)]
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		rowMin := cur[0]
		for j := 1; j <= m; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			d := min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				d = min(d, prev2[j-2]+1)
			}
			cur[j] = d
			rowMin = min(rowMin, d)
		}
		if rowMin > k {
			return false
		}
		prev2, prev, cur = prev, cur, prev2
	}
	for _, d := range prev {
		if d <= k {
			return true
		}
	}
	return false
}

// PlanEntries are the palette's "go to plan X" entries: every plan but the open one.
func PlanEntries(rows []PlanRow) []PalEntry {
	var out []PalEntry
	for _, r := range rows {
		if !r.Open {
			out = append(out, PalEntry{Kind: PalPlan, ID: r.Page, Name: Tf("List %s", r.Name), Alias: r.Name, Desc: "list"})
		}
	}
	return out
}

// PalRank filters and orders the candidates for a query; an empty query lists the
// commands, environments and plans only.
func PalRank(query string, all []PalEntry) []PalEntry { return PalRankPage(query, "", all) }

// PalRankPage is PalRank on a page (16 §3.5): an empty query lists the page's own commands
// first, in PageCommands order, then its parts, then the rest as PalRank does; a typed query
// still matches everything, and between equal scores the page's commands (in that order)
// and parts come first.
func PalRankPage(query, page string, all []PalEntry) []PalEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	pq := newPalQuery(q)
	own := map[string]int{}
	for i, id := range PageCommands(page) {
		own[id] = i + 1
	}
	// rank: 0 not the page's; then the page's commands by table order, then its parts
	rank := func(e PalEntry) int {
		switch {
		case e.Kind == PalCommand && own[e.ID] > 0:
			return own[e.ID]
		case e.Kind == PalPart && page != "":
			return len(own) + 1
		}
		return 0
	}
	var out []PalEntry
	for _, e := range all {
		if q == "" && (e.Kind == PalMod || e.Kind == PalPlace) {
			continue
		}
		if s := pq.score(e); s > 0 {
			e.Score, e.Own = s, rank(e) > 0
			out = append(out, e)
		}
	}
	// what the program has comes before Mods named alike; a match by chance after both
	tier := func(e PalEntry) int {
		switch {
		case q == "" || e.Score < 3:
			return 0
		case e.Kind == PalMod || e.Score == 3: // 3: found through a typo
			return 1
		}
		return 2
	}
	if slices.ContainsFunc(out, func(e PalEntry) bool { return tier(e) > 0 }) {
		out = slices.DeleteFunc(out, func(e PalEntry) bool { return e.Score == 2 })
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if ta, tb := tier(a), tier(b); ta != tb {
			return ta > tb
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if ra, rb := rank(a), rank(b); (ra > 0) != (rb > 0) {
			return ra > 0
		} else if ra != rb {
			return ra < rb
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if q != "" && len(a.Name) != len(b.Name) {
			return len(a.Name) < len(b.Name)
		}
		return false
	})
	return out
}
