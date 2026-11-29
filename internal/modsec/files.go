package modsec

import (
	"bytes"
	"html"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Version of the scan: reports written by another version are scanned again.
const Version = 2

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
	Hits  []Hit `json:"hits,omitempty"`
	Level Level `json:"level"`
	Caps  Bit   `json:"caps,omitempty"` // what the Mod's code can do, for the details line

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

// A script that downloads (reScriptGet) and runs (reScriptRun) is a finding (05 §5.7).
var (
	reScriptGet = regexp.MustCompile(`(?i)invoke-webrequest|\biwr\b|\bcurl\b|\bwget\b|downloadfile|downloadstring|bitsadmin|certutil\s+-urlcache`)
	reScriptRun = regexp.MustCompile(`(?i)start-process|\bstart\s|invoke-expression|\biex\b|-encodedcommand|\bmshta\b|frombase64string|\.exe\b|rundll32|regsvr32`)
)

// letterTag: an element or key whose text the game shows as a letter, message or dialog.
var letterTag = regexp.MustCompile(`(?i)letter|dialog|message|popup|notice|alert|warning|window|text`)

var reTextPrefilter = regexp.MustCompile(`(?i)://|discord\.gg|qq|t\.me/`)

// ScanMod reads the Mod folder dir: every DLL (by content, through c), every file that is a
// program or hides one, and the XML texts with links. key names the folder's content (the
// snapshot): a report under key is returned without reading the folder. c may be nil.
func ScanMod(dir, key string, c Cache) (*Report, error) {
	if r, ok := Cached(key, c); ok {
		return r, nil
	}
	r := &Report{Version: Version}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	var xmlTotal int64
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			r.incomplete("unreadable: " + rel(dir, p))
			return nil
		}
		name := e.Name()
		if e.IsDir() {
			if p != dir && (name == ".git" || name == ".svn" || name == ".rimarcho") {
				return filepath.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() {
			return nil
		}
		r.Files++
		if r.Files > maxEntries {
			r.incomplete("more than 200,000 files: the rest not read")
			return filepath.SkipAll
		}
		info, err := e.Info()
		if err != nil {
			return nil
		}
		r.Bytes += info.Size()
		rp := rel(dir, p)
		ext := strings.ToLower(filepath.Ext(name))
		switch {
		case ext == ".dll":
			r.dll(p, rp, info.Size(), c)
		case programExt[ext] != "":
			r.Programs = append(r.Programs, FileHit{Rel: rp, Kind: "program", Detail: strings.TrimPrefix(ext, ".")})
		case scriptExt[ext]:
			r.Programs = append(r.Programs, script(p, rp))
		case shortcutExt[ext]:
			h := script(p, rp)
			h.Kind = "shortcut"
			r.Programs = append(r.Programs, h)
		case nativeExt[ext]:
			r.Programs = append(r.Programs, FileHit{Rel: rp, Kind: "native", Detail: strings.TrimPrefix(ext, ".")})
		case ext == ".xml" && textDir(rp) != "":
			if info.Size() > maxXMLFile || xmlTotal+info.Size() > maxXMLTotal {
				r.incomplete("XML too large to read for links: " + rp)
				return nil
			}
			xmlTotal += info.Size()
			r.xmlTexts(p, rp, textDir(rp))
		// Headers are read for unknown extensions and for media outside their usual folders:
		// opening every texture made a first scan nine times slower (18 §2).
		case !contentExt[ext] || !inContentDir(rp) && mediaExt(ext):
			switch k := header(p); {
			case k == "pe" && mediaExt(ext):
				r.Programs = append(r.Programs, FileHit{Rel: rp, Kind: "disguised", Detail: strings.TrimPrefix(ext, ".")})
			case k == "pe" && (strings.Contains(strings.ToLower(name), ".dll") || strings.Contains(strings.ToLower(name), ".exe") || backupExt[ext]):
				r.Programs = append(r.Programs, FileHit{Rel: rp, Kind: "copy", Detail: "a renamed program or DLL (a backup)"})
			case k == "pe":
				r.Programs = append(r.Programs, FileHit{Rel: rp, Kind: "program", Detail: strings.TrimPrefix(ext, ".")})
			case k != "":
				r.Programs = append(r.Programs, FileHit{Rel: rp, Kind: k, Detail: strings.TrimPrefix(ext, ".")})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(r.Programs, func(i, j int) bool { return r.Programs[i].Rel < r.Programs[j].Rel })
	r.rate()
	if c != nil && key != "" {
		c.PutMod(key, r)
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
	return r, true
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

func rel(dir, p string) string {
	s, err := filepath.Rel(dir, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(s)
}

// dll reads one DLL: from the cache by SHA-256, or scanned now.
func (r *Report) dll(p, rp string, size int64, c Cache) {
	if size > MaxDLL {
		r.incomplete(rp + " is larger than 64 MB: not read")
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		r.incomplete("unreadable: " + rp)
		return
	}
	sha := sha256Hex(b)
	var d *DLL
	if c != nil {
		if x, ok := c.DLL(sha); ok {
			d = x
		}
	}
	if d == nil {
		d = scanBytes(p, b)
		if c != nil {
			c.PutDLL(d)
		}
	}
	r.DLLs = append(r.DLLs, FileDLL{Rel: rp, SHA256: d.SHA256})
	r.dlls = append(r.dlls, d)
}

// script reads a script's first 256 KB for download-and-run commands.
func script(p, rp string) FileHit {
	h := FileHit{Rel: rp, Kind: "script", Detail: strings.TrimPrefix(strings.ToLower(filepath.Ext(rp)), ".")}
	f, err := os.Open(p)
	if err != nil {
		return h
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 256<<10))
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
func (r *Report) xmlTexts(p, rp, where string) {
	b, err := os.ReadFile(p)
	if err != nil {
		r.incomplete("unreadable: " + rp)
		return
	}
	locs := reTextPrefilter.FindAllIndex(b, 50)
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
