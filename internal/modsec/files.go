package modsec

import (
	"bytes"
	"context"
	"html"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Version of the scan: reports written by another version are scanned again (6: a
// native function's name that is only compared is no call by name, GitHub #116).
const Version = 6

// Limits of one Mod's scan; past one, the report says the analysis is incomplete.
const (
	maxEntries  = 200000
	maxXMLFile  = 8 << 20
	maxXMLTotal = 128 << 20
	textsKept   = 30
	headerBytes = 64
)

// Report is what one Mod folder holds and can do (05 §5.7), cached by the Mod's snapshot.
type Report struct {
	Version    int       `json:"version"`
	Files      int       `json:"files"`
	Bytes      int64     `json:"bytes"`
	DLLs       []FileDLL `json:"dlls,omitempty"`
	Programs   []FileHit `json:"programs,omitempty"`
	Texts      []TextHit `json:"texts,omitempty"`
	Incomplete []string  `json:"incomplete,omitempty"`
	// Hits, Level and Caps are the rating (rate.go), kept with the report
	Hits  []Hit  `json:"hits,omitempty"`
	Level Level  `json:"level"`
	Caps  Bit    `json:"caps,omitempty"` // what the Mod's code can do, for the details line
	Net   NetUse `json:"net,omitempty"`  // how its loaded code uses the network (the worth-knowing item)
	// Libs counts the DLLs libraries.json named when the report was rated: another count now
	// means a longer list, and the report is rated again from what is stored
	Libs int `json:"libs,omitempty"`

	dlls  []*DLL // the DLLs, by DLLs' index (from the cache or just read)
	texts Bit    // the union of Texts' bits
}

// FileDLL is one DLL of the folder.
type FileDLL struct {
	Rel    string `json:"rel"`
	SHA256 string `json:"sha256"`
}

// FileHit is one file that is a program, a script or a shortcut, or hides one.
type FileHit struct {
	Rel    string `json:"rel"`
	Kind   string `json:"kind"` // program, script, shortcut, disguised, copy, native
	Detail string `json:"detail,omitempty"`
	Bits   Bit    `json:"bits,omitempty"` // a script's classes (shell, download …)
}

// TextHit is one text in the Mod's XML that holds a link or an invite.
type TextHit struct {
	Rel     string `json:"rel"`
	Tag     string `json:"tag"`
	Text    string `json:"text"`
	Bits    Bit    `json:"bits"`
	Letter  bool   `json:"letter,omitempty"` // the element names a letter, message or dialog text
	Line    int    `json:"line,omitempty"`
	Defined string `json:"in,omitempty"` // Keyed, DefInjected, Defs or Patches
}

// DLLOf returns the scanned DLL of entry i.
func (r *Report) DLLOf(i int) *DLL {
	if i < len(r.dlls) {
		return r.dlls[i]
	}
	return nil
}

// Cache keeps DLL reports by SHA-256 and Mod reports by key (app/seccache.go).
type Cache interface {
	DLL(sha string) (*DLL, bool)
	PutDLL(d *DLL)
	Mod(key string) (*Report, bool)
	PutMod(key string, r *Report)
	Part(key string) (*Part, bool) // a Mod's scan cut short
	PutPart(key string, p *Part)
	DropPart(key string)
}

var (
	programExt  = map[string]string{".exe": "program", ".scr": "program", ".com": "program", ".pif": "program", ".msi": "program", ".msix": "program", ".appx": "program", ".cpl": "program", ".jar": "program"}
	scriptExt   = map[string]bool{".bat": true, ".cmd": true, ".ps1": true, ".psm1": true, ".vbs": true, ".vbe": true, ".jse": true, ".wsf": true, ".wsh": true, ".hta": true}
	shortcutExt = map[string]bool{".lnk": true}
	nativeExt   = map[string]bool{".so": true, ".dylib": true, ".sys": true}
	// content extensions whose header is not read where they usually are
	contentExt = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".dds": true, ".psd": true, ".xml": true, ".txt": true,
		".md": true, ".ogg": true, ".wav": true, ".mp3": true, ".ttf": true, ".otf": true, ".json": true, ".csv": true, ".cs": true,
		".csproj": true, ".sln": true, ".pdb": true, ".mdb": true, ".props": true, ".targets": true, ".yml": true, ".yaml": true,
		".html": true, ".css": true, ".gif": true, ".tga": true, ".bmp": true, ".svg": true, ".xcf": true, ".blend": true,
		".gitignore": true, ".gitattributes": true, ".editorconfig": true, ".user": true, ".config": true, ".bundle": true,
		".assetbundle": true, ".manifest": true, ".shader": true, ".mat": true, ".asset": true, ".prefab": true, ".meta": true,
		".pdn": true, ".kra": true, ".webp": true, ".ico": true, ".flac": true, ".pdf": true, ".docx": true, ".rtf": true, ".log": true,
		".ini": true, ".cfg": true, ".toml": true, ".lua": true, ".py": true, ".sh": true, ".bak": true, ".po": true, ".resx": true,
		".rws": true, ".rsc": true, ".zip": true, ".7z": true, ".rar": true, ".dll": true, ".xnb": true, ".obj": true, ".fbx": true}
	// folders where content files are expected
	contentDirs = map[string]bool{"textures": true, "sounds": true, "about": true, "languages": true, "defs": true, "patches": true,
		"source": true, "src": true, "assetbundles": true, "materials": true, "news": true}
)

// A script that downloads (reScriptGet) and runs (reScriptRun) is a finding (05 §5.7). The
// patterns ship encoded, in strings.txt.
var (
	reScriptGet = regexp.MustCompile(patterns["scriptget"])
	reScriptRun = regexp.MustCompile(patterns["scriptrun"])
)

// letterTag: an element or key whose text the game shows as a letter, message or dialog.
var letterTag = regexp.MustCompile(`(?i)letter|dialog|message|popup|notice|alert|warning|window|text`)

// reTextPrefilter is what textPrefilter finds; it is kept as the reference the tests hold
// textPrefilter to.
var reTextPrefilter = regexp.MustCompile(`(?i)://|discord\.gg|qq|t\.me/`)

// textPrefilter is reTextPrefilter.FindAllIndex(b, n) without the regexp engine: run over
// every Defs, Keyed and Patches file of a Mod, the case-insensitive regexp was a quarter of a
// security scan's time (2026-12-11). Same matches, case folded as the regexp folds them
// (the long s, U+017F, is an s).
func textPrefilter(b []byte, n int) [][]int {
	var out [][]int
	for i := 0; i < len(b) && len(out) < n; i++ {
		var l int
		switch b[i] {
		case ':':
			l = foldAt(b, i, "://")
		case 'd', 'D':
			l = foldAt(b, i, "discord.gg")
		case 'q', 'Q':
			l = foldAt(b, i, "qq")
		case 't', 'T':
			l = foldAt(b, i, "t.me/")
		}
		if l > 0 {
			out = append(out, []int{i, i + l})
			i += l - 1
		}
	}
	return out
}

// foldAt is the length of lit (lower case ASCII) at b[i:], ASCII letters in either case and
// an s also as U+017F; 0 when it is not there.
func foldAt(b []byte, i int, lit string) int {
	j := i
	for k := 0; k < len(lit); k++ {
		c := lit[k]
		switch {
		case j < len(b) && (b[j] == c || c >= 'a' && c <= 'z' && b[j] == c-'a'+'A'):
			j++
		case c == 's' && j+1 < len(b) && b[j] == 0xc5 && b[j+1] == 0xbf:
			j += 2
		default:
			return 0
		}
	}
	return j - i
}

// ScanMod reads the Mod folder dir: every DLL (by content, through c), every file that is a
// program or hides one, and the XML texts with links. key names the folder's content (the
// snapshot): a report under key is returned without reading the folder. c may be nil.
//
// When ctx ends, ScanMod returns ctx's error at once, even while a file or folder read is
// stuck (that read is left behind; it shares nothing with the scan). It stores no report
// then, only a Part under key: the next ScanMod goes on after the last file read.
func ScanMod(ctx context.Context, dir, key string, c Cache) (*Report, error) {
	if r, ok := Cached(key, c); ok {
		return r, nil
	}
	s := newModScan(ctx, key, c)
	real, err := await(ctx, func() string {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			return real
		}
		return dir
	})
	if err == nil {
		err = s.folder(real, "")
	}
	if ctx.Err() != nil {
		s.save()
		return nil, ctx.Err()
	}
	if err != nil && err != fs.SkipAll {
		return nil, err
	}
	r := s.r
	sort.Slice(r.Programs, func(i, j int) bool { return r.Programs[i].Rel < r.Programs[j].Rel })
	r.rate()
	if s.keeps() {
		c.PutMod(key, r)
		if s.parts {
			c.DropPart(key)
		}
	}
	return r, nil
}

// Cached is the report stored under key, without reading any folder (false when it or one
// of its DLLs is not in c).
func Cached(key string, c Cache) (*Report, bool) {
	if c == nil || key == "" {
		return nil, false
	}
	r, ok := CachedHead(key, c)
	if !ok || !r.Attach(c) {
		return nil, false
	}
	return r, true
}

// CachedHead is the report stored under key without its DLLs: its level, hits and
// capabilities, from one file. DLLOf is nil until Attach.
func CachedHead(key string, c Cache) (*Report, bool) {
	if c == nil || key == "" {
		return nil, false
	}
	r, ok := c.Mod(key)
	if !ok || r.Version != Version {
		return nil, false
	}
	for _, t := range r.Texts {
		r.texts |= t.Bits
	}
	if r.Libs != r.libraries() {
		if !r.Attach(c) {
			return nil, false
		}
		r.rate()
		c.PutMod(key, r)
	}
	return r, true
}

// libraries counts the DLLs libraries.json names.
func (r *Report) libraries() (n int) {
	for _, f := range r.DLLs {
		if knownLibrary(f.SHA256) != "" {
			n++
		}
	}
	return n
}

// Attach reads a head's DLLs from the cache; false when one is gone.
func (r *Report) Attach(c Cache) bool {
	if r.dlls != nil {
		return true
	}
	if !r.attach(c) {
		return false
	}
	return true
}

// attach takes a cached report's DLLs from the cache; false when one is gone.
func (r *Report) attach(c Cache) bool {
	dlls := make([]*DLL, len(r.DLLs))
	for i, f := range r.DLLs {
		d, ok := c.DLL(f.SHA256)
		if !ok {
			return false
		}
		if lib := knownLibrary(f.SHA256); lib != "" {
			d.Library = lib // also when it was read before the list named it
		}
		dlls[i] = d
	}
	r.dlls = dlls
	return true
}

func (r *Report) incomplete(why string) {
	if len(r.Incomplete) < 10 {
		r.Incomplete = append(r.Incomplete, why)
	}
}

// script reads a script's first 256 KB for download-and-run commands.
func script(p, rp string) FileHit {
	h := FileHit{Rel: rp, Kind: "script", Detail: strings.TrimPrefix(strings.ToLower(filepath.Ext(rp)), ".")}
	readHook(p)
	f, err := os.Open(p)
	if err != nil {
		return h
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 256<<10))
	return rateScript(h, b)
}

func rateScript(h FileHit, b []byte) FileHit {
	if bytes.IndexByte(b, 0) >= 0 { // a shortcut or UTF-16 script: its text without the zero bytes
		b = bytes.ReplaceAll(b, []byte{0}, nil)
	}
	if m := reScriptGet.Find(b); m != nil {
		h.Bits |= Net | Download
		h.Detail += ": " + string(m)
	}
	if m := reScriptRun.Find(b); m != nil {
		h.Bits |= Process
		h.Detail += ": " + string(m)
	}
	h.Bits |= classify(string(b)) & (SShell | SDefender | SAutostart | endpoints | SPayload | sensitive)
	return h
}

// header reads a file's first bytes: a Windows program, a Linux or macOS binary, or nothing.
func header(p string) string {
	readHook(p)
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, 4096)
	n, _ := io.ReadFull(f, b)
	b = b[:n]
	switch {
	case hasPE(b):
		return "pe"
	case bytes.HasPrefix(b, []byte("\x7fELF")), bytes.HasPrefix(b, []byte{0xcf, 0xfa, 0xed, 0xfe}), bytes.HasPrefix(b, []byte{0xca, 0xfe, 0xba, 0xbe}):
		return "native"
	}
	return ""
}

var backupExt = map[string]bool{".bak": true, ".old": true, ".orig": true, ".backup": true, ".new": true, ".prev": true}

func mediaExt(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".dds", ".ogg", ".wav", ".mp3", ".txt", ".xml", ".json", ".gif", ".bmp", ".tga", ".psd":
		return true
	}
	return false
}

// inContentDir: the file is under a folder where content files are expected, or is a
// preview or readme at the top.
func inContentDir(rp string) bool {
	segs := strings.Split(strings.ToLower(rp), "/")
	if len(segs) == 1 {
		return true
	}
	for _, s := range segs[:len(segs)-1] {
		if contentDirs[s] {
			return true
		}
	}
	return false
}

// textDir: where an XML file's texts are shown from (Keyed, DefInjected, Defs, Patches), or "".
func textDir(rp string) string {
	segs := strings.Split(strings.ToLower(rp), "/")
	for _, s := range segs[:len(segs)-1] {
		switch s {
		case "keyed":
			return "Keyed"
		case "definjected":
			return "DefInjected"
		case "defs":
			return "Defs"
		case "patches":
			return "Patches"
		}
	}
	return ""
}

// xmlTexts finds the elements of one XML file whose text holds a link or an invite.
func (r *Report) xmlTexts(b []byte, rp, where string) {
	locs := textPrefilter(b, 50)
	last := -1
	for _, l := range locs {
		start := bytes.LastIndexByte(b[:l[0]], '>')
		if start < 0 || start <= last {
			continue
		}
		end := bytes.IndexByte(b[l[0]:], '<')
		if end < 0 {
			continue
		}
		end += l[0]
		last = start
		tagStart := bytes.LastIndexByte(b[:start], '<')
		if tagStart < 0 {
			continue
		}
		tag := string(b[tagStart+1 : start])
		if i := strings.IndexAny(tag, " \t\r\n/"); i >= 0 {
			tag = tag[:i]
		}
		if strings.HasPrefix(tag, "!") || strings.HasPrefix(tag, "?") {
			continue // a comment or declaration
		}
		text := html.UnescapeString(strings.TrimSpace(string(b[start+1 : end])))
		bits := classify(text)
		if bits&(SURL|SInvite|SPayload|endpoints) == 0 {
			continue
		}
		r.texts |= bits
		if len(r.Texts) < textsKept {
			r.Texts = append(r.Texts, TextHit{Rel: rp, Tag: tag, Text: clip(text, 200), Bits: bits,
				Letter: letterTag.MatchString(tag), Line: 1 + bytes.Count(b[:start], []byte{'\n'}), Defined: where})
		}
	}
}
