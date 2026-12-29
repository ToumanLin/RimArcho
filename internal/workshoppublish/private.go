package workshoppublish

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// A Workshop item is public: before an upload every file is searched for what an author
// rarely means to give away, keys and the paths of their own computer (13 §4.4). It only
// warns, and never repeats a key.

// privateSign is one thing to look for. A file is matched against re only when it holds one
// of words, so a large Mod costs little more than its hashing.
type privateSign struct {
	what  string
	words []string
	re    *regexp.Regexp // group 1 is the key or the user name
	path  bool
}

const notInWord = `(?:^|[^A-Za-z0-9_-])`

func keySign(what, re string, words ...string) privateSign {
	return privateSign{what: what, words: words, re: regexp.MustCompile(notInWord + `(` + re + `)`)}
}

var privateSigns = []privateSign{
	{what: "a private key", words: []string{"PRIVATE KEY-----"}, re: regexp.MustCompile(`(-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----)`)},
	keySign("a GitHub token", `gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{60,}`, "ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"),
	keySign("a GitLab token", `glpat-[A-Za-z0-9_-]{20,}`, "glpat-"),
	keySign("an API key of an AI service", `sk-[A-Za-z0-9]{40,}|sk-(?:proj|svcacct|ant-[a-z0-9]+|or-v1)-[A-Za-z0-9_-]{40,}|hf_[A-Za-z0-9]{34,}`, "sk-", "hf_"),
	keySign("a Google API key", `AIza[A-Za-z0-9_-]{35}`, "AIza"),
	keySign("an AWS access key", `(?:AKIA|ASIA)[A-Z0-9]{16}`, "AKIA", "ASIA"),
	keySign("a Slack token", `xox[abprs]-[A-Za-z0-9-]{20,}`, "xoxa-", "xoxb-", "xoxp-", "xoxr-", "xoxs-"),
	keySign("a Discord webhook", `https://(?:[a-z]+\.)?discord(?:app)?\.com/api/webhooks/[0-9]+/[A-Za-z0-9_-]{40,}`, "/api/webhooks/"),
	{path: true, words: []string{`:\Users\`, `:\\Users\\`, ":/Users/", `:\users\`, `:\\users\\`, ":/users/"},
		re: regexp.MustCompile(`(?:^|[^A-Za-z0-9])[A-Za-z]:(?:\\{1,2}|/)[Uu]sers(?:\\{1,2}|/)([^\\/:*?"<>|\x00-\x1f]{1,64})[\\/][^:*?"<>|\x00-\x1f]*`)},
	{path: true, words: []string{"/home/", "/Users/"},
		re: regexp.MustCompile(`(?:^|[^A-Za-z0-9_.:/\\*-])/(?:home|Users)/([A-Za-z0-9._-]{1,32})/[^:*?"<>|\x00-\x1f]*`)},
}

// nobody are user names that name no person: build servers, shared folders, examples.
var nobody = []string{"public", "default", "default user", "all users", "user", "username", "user name", "your name", "yourname", "you", "me", "name",
	"admin", "administrator", "root", "player", "steamuser", "runner", "runneradmin", "containeradministrator", "vsts", "vssadministrator", "appveyor", "travis", "circleci"}

func personal(user string) bool {
	return !slices.Contains(nobody, strings.ToLower(strings.TrimSpace(user))) && !strings.ContainsAny(user, "%${}[]()") && strings.Trim(user, ". _-xX") != ""
}

// example reports a key that is only a placeholder, such as ghp_xxxxxxxx.
func example(key string) bool {
	if strings.HasPrefix(key, "-----") {
		return false
	}
	seen := map[rune]bool{}
	for _, r := range key[len(key)/3:] {
		seen[r] = true
	}
	return len(seen) < 6
}

// mediaNames are pictures, sounds and packed assets: large, and not where these are written.
var mediaNames = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".dds", ".psd", ".ogg", ".wav", ".mp3", ".mp4", ".webm", ".ttf", ".otf"}

func searchable(rel string) bool { return !slices.Contains(mediaNames, strings.ToLower(path.Ext(rel))) }

const (
	privateWindow  = 1 << 20
	privateOverlap = 4 << 10 // longer than any sign, in UTF-16 too
)

// privateSearch is a Writer that looks for the signs in what passes through it, as it is
// and, for the texts in a DLL's code, as UTF-16.
type privateSearch struct {
	buf   []byte
	found map[int]string // by privateSigns index: the first path, "" for a key
}

func (s *privateSearch) Write(b []byte) (int, error) {
	n := len(b)
	for len(b) > 0 {
		k := min(len(b), privateWindow-len(s.buf))
		s.buf, b = append(s.buf, b[:k]...), b[k:]
		if len(s.buf) == privateWindow {
			s.search()
			s.buf = append(s.buf[:0], s.buf[privateWindow-privateOverlap:]...)
		}
	}
	return n, nil
}

func (s *privateSearch) search() {
	s.match(s.buf)
	s.match(utf16Texts(s.buf))
}

func (s *privateSearch) match(b []byte) {
	for i, sign := range privateSigns {
		if _, ok := s.found[i]; ok || !slices.ContainsFunc(sign.words, func(w string) bool { return bytes.Contains(b, []byte(w)) }) {
			continue
		}
		for _, m := range sign.re.FindAllSubmatchIndex(b, -1) {
			text := string(b[m[2]:m[3]])
			if sign.path && !personal(text) || !sign.path && example(text) {
				continue
			}
			if s.found == nil {
				s.found = map[int]string{}
			}
			s.found[i] = ""
			if sign.path { // where it is, without the name
				whole := string(b[m[0]:m[1]])
				at := strings.Index(whole, text)
				s.found[i] = strings.TrimLeft(whole[:at], "\x00 \t\r\n\"'=(>,;") + "…" + shortTail(whole[at+len(text):])
			}
			break
		}
	}
}

// shortTail keeps a path's end, where the file name is.
func shortTail(p string) string {
	r := []rune(strings.ToValidUTF8(p, "?"))
	if len(r) <= 80 {
		return string(r)
	}
	tail := string(r[len(r)-80:])
	if i := strings.IndexAny(tail, `\/`); i > 0 {
		tail = tail[i:]
	}
	return tail
}

// utf16Texts are the plain ASCII texts b holds as UTF-16, one a line.
func utf16Texts(b []byte) []byte {
	var out []byte
	for i := 0; i+1 < len(b); {
		j := i
		for j+1 < len(b) && b[j+1] == 0 && b[j] >= 0x20 && b[j] < 0x7f {
			j += 2
		}
		if j-i < 16 {
			i = max(j, i+1)
			continue
		}
		for ; i < j; i += 2 {
			out = append(out, b[i])
		}
		out = append(out, '\n')
	}
	return out
}

// privateFound collects the signs over a whole Mod.
type privateFound struct {
	files map[int][]string
	path  map[int]string
}

func (p *privateFound) add(rel string, s *privateSearch) {
	s.search()
	s.buf = nil
	for i, at := range s.found {
		if p.files == nil {
			p.files, p.path = map[int][]string{}, map[int]string{}
		}
		if p.files[i] == nil {
			p.path[i] = at
		}
		p.files[i] = append(p.files[i], rel)
	}
}

// warnings has one line for each sign, naming the first files.
func (p *privateFound) warnings() []string {
	var out []string
	for i, sign := range privateSigns {
		files := p.files[i]
		if len(files) == 0 {
			continue
		}
		names := strings.Join(files[:min(3, len(files))], ", ")
		if more := len(files) - 3; more > 0 {
			names += fmt.Sprintf(" and %d more", more)
		}
		if sign.path {
			out = append(out, fmt.Sprintf("%s: a path with a computer's user name (%s), which anyone who downloads the Mod can read; if it is yours and the file a DLL, build with DebugType none, or with PathMap", names, p.path[i]))
			continue
		}
		out = append(out, fmt.Sprintf("%s: what looks like %s, which anyone who downloads the Mod could use; remove it, and revoke it if it was ever published", names, sign.what))
	}
	return out
}
