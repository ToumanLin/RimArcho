package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// A changelog file shipped inside the Mod (16 §2.9): Changelog.md, CHANGELOG.txt,
// About/Changelog.txt and the like. A scan keeps only the files' hashes, not their text,
// so the text is kept here when it is first read (cache/changenotes/file-<Lineage>-<snapshot>.json):
// an update whose old text was kept shows the sections the new text added; otherwise the
// sections above the old version's heading, else the newest section.

var changelogName = regexp.MustCompile(`(?i)^(change[ _-]?log|changes|release[ _-]?notes|update[ _-]?notes|patch[ _-]?notes|news|history)(\.(md|markdown|txt))?$`)

// changelogMax is the most of a file that is read.
const changelogMax = 256 << 10

type fileNotesCache struct {
	Rel  string `json:"rel"`
	Text string `json:"text"`
}

// changelogFile finds the Mod's changelog file: its folder first, then About/.
func changelogFile(dir string) string {
	for _, sub := range []string{"", "About"} {
		es, err := os.ReadDir(filepath.Join(dir, sub))
		if err != nil {
			continue
		}
		for _, e := range es {
			if !e.IsDir() && changelogName.MatchString(e.Name()) {
				return filepath.ToSlash(filepath.Join(sub, e.Name()))
			}
		}
	}
	return ""
}

func readChangelog(path string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	b := make([]byte, changelogMax)
	n, _ := f.Read(b)
	b = bytes.TrimPrefix(b[:n], []byte("\xef\xbb\xbf"))
	if !utf8.Valid(b) {
		b = []byte(strings.ToValidUTF8(string(b), ""))
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n"), true
}

// fileNotes are the notes the Mod's changelog file has for the update before → after.
// The files on disk are the after copy's only while after is the Mod's snapshot.
func (a *App) fileNotes(ix *Index, m *store.Mod, before, after int64) *ChangeNotes {
	if after != m.SnapID || after == 0 {
		return nil
	}
	dir := ix.ModDir(m)
	rel := changelogFile(dir)
	if rel == "" {
		return nil
	}
	if before != 0 {
		x, _ := a.Store.SnapshotFiles(before)
		y, _ := a.Store.SnapshotFiles(after)
		key := strings.ToLower(rel)
		if fx, ok := x[key]; ok {
			if fy, ok := y[key]; ok && fx.Size == fy.Size && bytes.Equal(fx.Hash, fy.Hash) {
				// the update left it as it was: its kept text is the new copy's too
				var old fileNotesCache
				if a.readNotesCache(fileNotesName(m.LineageID, before), &old) {
					a.keepChangelog(m.LineageID, before, after, old)
				}
				return nil
			}
		}
	}
	text, ok := readChangelog(filepath.Join(dir, filepath.FromSlash(rel)))
	if !ok {
		return nil
	}
	a.keepChangelog(m.LineageID, before, after, fileNotesCache{Rel: rel, Text: text})
	n := &ChangeNotes{Source: "file", File: rel}
	secs := changelogSections(text)
	if len(secs) == 0 {
		return nil
	}
	var old fileNotesCache
	var picked []changelogSection
	switch {
	case before != 0 && a.readNotesCache(fileNotesName(m.LineageID, before), &old):
		seen := map[string]bool{}
		for _, s := range changelogSections(old.Text) {
			seen[s.key()] = true
		}
		for _, s := range secs {
			if !seen[s.key()] {
				picked = append(picked, s)
			}
		}
	default:
		picked = sinceVersion(secs, a.oldModVersion(before))
		if picked == nil {
			picked, n.Latest = secs[:1], true
		}
	}
	for i, s := range picked {
		if i >= notesShown {
			n.Older = len(picked) - i
			break
		}
		n.Entries = append(n.Entries, ChangeNote{Title: s.head, Text: clip(markdownBBCode(s.body))})
	}
	if len(n.Entries) == 0 {
		return nil
	}
	return n
}

func fileNotesName(lineage string, snap int64) string {
	return cacheName("file-" + lineage + "-" + strconv.FormatInt(snap, 10))
}

// keepChangelog keeps the text of the changelog of copy after, for the next update, when
// it is not kept yet; the Lineage's other kept texts, but before's, are removed: only the
// newest update reads them (02).
func (a *App) keepChangelog(lineage string, before, after int64, c fileNotesCache) {
	var have fileNotesCache
	if a.readNotesCache(fileNotesName(lineage, after), &have) && have == c {
		return
	}
	a.storeNotesCache(fileNotesName(lineage, after), &c)
	keep := map[string]bool{fileNotesName(lineage, after) + ".json": true, fileNotesName(lineage, before) + ".json": true}
	prefix := cacheName("file-" + lineage + "-")
	es, _ := os.ReadDir(a.cacheDir("changenotes"))
	for _, e := range es {
		n := e.Name()
		if snap, ok := strings.CutPrefix(n, prefix); ok && isDigits(strings.TrimSuffix(snap, ".json")) && !keep[n] {
			os.Remove(filepath.Join(a.cacheDir("changenotes"), n))
		}
	}
}

// oldModVersion is About.xml's modVersion in snapshot id.
func (a *App) oldModVersion(id int64) string {
	if id == 0 {
		return ""
	}
	infos, _ := a.Store.SnapInfos([]int64{id})
	x := infos[id]
	if x == nil {
		return ""
	}
	var d scan.Decl
	if json.Unmarshal([]byte(x.DeclBlob), &d) != nil {
		return ""
	}
	return strings.TrimSpace(d.ModVersion)
}

type changelogSection struct{ head, body string }

func (s changelogSection) key() string {
	return strings.Join(strings.Fields(strings.ToLower(s.head+" "+s.body)), " ")
}

var (
	mdHeading   = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.+?)\s*#*\s*$`)
	versionHead = regexp.MustCompile(`(?i)^\s*[\[(*]*\s*(v(er(sion)?)?\.?\s*)?\d+(\.\d+)+[a-z0-9.\-]*\b|^\s*[\[(*]*\s*(update|version|ver\.?|release)\s*v?\d|^\s*[\[(*]*\s*\d{4}[-/.]\d{1,2}[-/.]\d{1,2}`)
	setextRule  = regexp.MustCompile(`^\s*(=+|-{3,})\s*$`)
	versionNums = regexp.MustCompile(`\d+(\.\d+)+`)
)

// changelogSections splits a changelog into its entries at headings: Markdown headings,
// underlined lines, and lines that start with a version number or a date. A first heading
// with neither (the file's title) starts no entry.
func changelogSections(text string) []changelogSection {
	lines := strings.Split(text, "\n")
	var out []changelogSection
	var cur *changelogSection
	var body []string
	flush := func() {
		if cur != nil {
			cur.body = strings.TrimSpace(strings.Join(body, "\n"))
			if cur.body != "" || versionHead.MatchString(cur.head) {
				out = append(out, *cur)
			}
		}
		body = nil
	}
	for i := 0; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], " \t")
		head := ""
		if m := mdHeading.FindStringSubmatch(l); m != nil {
			head = m[1]
		} else if strings.TrimSpace(l) != "" && i+1 < len(lines) && setextRule.MatchString(lines[i+1]) && !strings.HasPrefix(strings.TrimSpace(l), "-") {
			head = strings.TrimSpace(l)
			i++
		} else if versionHead.MatchString(l) && len(l) < 80 && !strings.HasPrefix(strings.TrimSpace(l), "-") {
			head = strings.TrimSpace(l)
		}
		if head == "" {
			if cur != nil || strings.TrimSpace(l) != "" {
				if cur == nil {
					cur = &changelogSection{}
				}
				body = append(body, l)
			}
			continue
		}
		if cur != nil && cur.head == "" && len(out) == 0 && !hasVersionOrDate(head) {
			body = nil // a preface: dropped
		}
		flush()
		if !hasVersionOrDate(head) && len(out) == 0 && strings.Contains(strings.ToLower(head), "change") {
			cur = nil // the title ("Changelog")
			continue
		}
		cur = &changelogSection{head: strings.Trim(head, "*[] ")}
	}
	flush()
	if len(out) > 0 && out[0].head == "" && len(out) > 1 {
		out = out[1:]
	}
	return out
}

func hasVersionOrDate(s string) bool { return versionHead.MatchString(s) || versionNums.MatchString(s) }

// sinceVersion: the sections newer than the one for version old (the file newest first,
// or oldest first when its versions rise), nil when no heading names old.
func sinceVersion(secs []changelogSection, old string) []changelogSection {
	if old == "" {
		return nil
	}
	k := -1
	for i, s := range secs {
		if headNames(s.head, old) {
			k = i
			break
		}
	}
	if k < 0 {
		return nil
	}
	if rising(secs) {
		out := append([]changelogSection(nil), secs[k+1:]...)
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
		return nonNil(out)
	}
	return nonNil(secs[:k])
}

func nonNil(s []changelogSection) []changelogSection {
	if s == nil {
		return []changelogSection{}
	}
	return s
}

// headNames: a heading names version v as a whole number ("1.2" is not in "1.2.3").
func headNames(head, v string) bool {
	v = strings.TrimPrefix(strings.ToLower(v), "v")
	for _, n := range versionNums.FindAllString(head, -1) {
		if n == v {
			return true
		}
	}
	return false
}

// rising: the first and last headings' versions go up (a file that appends).
func rising(secs []changelogSection) bool {
	if len(secs) < 2 {
		return false
	}
	a, b := versionNums.FindString(secs[0].head), versionNums.FindString(secs[len(secs)-1].head)
	return a != "" && b != "" && versionLess(a, b)
}
