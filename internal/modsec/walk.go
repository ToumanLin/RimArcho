package modsec

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// ReadHook, when set, runs before each file of a Mod is read (tests: a slow or stuck disk).
var ReadHook atomic.Pointer[func(path string)]

func readHook(path string) {
	if h := ReadHook.Load(); h != nil {
		(*h)(path)
	}
}

// Part is a Mod folder's scan cut short (05 §5.7): what was read up to a file, so the next
// scan goes on from there. It is never a report: the Mod stays "not read yet".
type Part struct {
	Version int     `json:"version"`
	After   string  `json:"after,omitempty"` // the last file read (files are read in name order)
	XML     int64   `json:"xml,omitempty"`   // bytes of XML read for links
	Report  *Report `json:"report"`
}

// partEvery is how often a scan saves its Part, for a process that ends while a read is
// stuck: a Mod read in less never writes one.
const partEvery = time.Second

// await is f's result, or ctx's error as soon as ctx ends. f then goes on by itself (a read
// stuck in the OS cannot be cancelled), so f must change nothing the caller uses.
func await[T any](ctx context.Context, f func() T) (T, error) {
	var zero T
	if ctx.Done() == nil {
		return f(), nil
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	ch := make(chan T, 1)
	go func() { ch <- f() }()
	select {
	case v := <-ch:
		return v, nil
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// modScan is one ScanMod under way. Its state changes only between reads, so it is a valid
// Part whenever ctx ends.
type modScan struct {
	ctx   context.Context
	key   string
	c     Cache
	r     *Report
	after string // the last file read
	xml   int64
	saved time.Time
	parts bool // a Part may be stored under key
}

// newModScan starts from key's Part when there is one.
func newModScan(ctx context.Context, key string, c Cache) *modScan {
	s := &modScan{ctx: ctx, key: key, c: c, r: &Report{Version: Version}, saved: time.Now()}
	if !s.keeps() {
		return s
	}
	if p, ok := c.Part(key); ok {
		s.parts = true
		// a Part whose DLL reports are gone starts over
		if p.Version == Version && p.Report != nil && p.Report.Attach(c) {
			s.r, s.after, s.xml = p.Report, p.After, p.XML
		}
	}
	return s
}

func (s *modScan) keeps() bool { return s.c != nil && s.key != "" }

// save stores the Part.
func (s *modScan) save() {
	if !s.keeps() {
		return
	}
	s.parts = true
	s.c.PutPart(s.key, &Part{Version: Version, After: s.after, XML: s.xml, Report: s.r})
	s.saved = time.Now()
}

// behind: rp (a file or folder) was read before the Part was saved. Folders are walked in
// name order, so one before the last file read is done as a whole.
func (s *modScan) behind(rp string) bool {
	if s.after == "" {
		return false
	}
	a, b := strings.Split(rp, "/"), strings.Split(s.after, "/")
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) == len(b)
}

type entry struct {
	fs.DirEntry
	size int64 // -1 when it could not be read
}

type listing struct {
	ents []entry
	err  error
}

func list(dir string) listing {
	ents, err := os.ReadDir(dir) // in name order
	l := listing{err: err}
	for _, e := range ents {
		x := entry{e, -1}
		if e.Type().IsRegular() {
			if info, err := e.Info(); err == nil {
				x.size = info.Size()
			}
		}
		l.ents = append(l.ents, x)
	}
	return l
}

// folder reads the folder dir, whose path in the Mod is at ("" for the Mod's own).
// fs.SkipAll: past maxEntries.
func (s *modScan) folder(dir, at string) error {
	l, err := await(s.ctx, func() listing { return list(dir) })
	if err != nil {
		return err
	}
	if l.err != nil {
		if at == "" {
			return l.err
		}
		s.r.incomplete("unreadable: " + at)
	}
	for _, e := range l.ents {
		name := e.Name()
		p, rp := filepath.Join(dir, name), name
		if at != "" {
			rp = at + "/" + name
		}
		if s.behind(rp) {
			continue
		}
		var err error
		switch {
		case e.IsDir():
			if name == ".git" || name == ".svn" || name == ".rimarcho" {
				continue
			}
			err = s.folder(p, rp)
		case e.Type().IsRegular():
			err = s.file(p, rp, e.size)
		}
		if err != nil {
			return err
		}
		if s.keeps() && time.Since(s.saved) > partEvery {
			s.save()
		}
	}
	return nil
}

// file reads one file; it counts as read once its reads are done.
func (s *modScan) file(p, rp string, size int64) error {
	r := s.r
	if r.Files >= maxEntries {
		r.Files++
		r.incomplete("more than 200,000 files: the rest not read")
		return fs.SkipAll
	}
	if size >= 0 {
		xml, err := s.content(p, rp, size)
		if err != nil {
			return err
		}
		r.Bytes += size
		s.xml += xml
	}
	r.Files++
	s.after = rp
	return nil
}

// content rates what one file holds; it returns the XML bytes read. An error is ctx's, and
// the report has not changed then.
func (s *modScan) content(p, rp string, size int64) (xml int64, err error) {
	r := s.r
	name := strings.ToLower(filepath.Base(p))
	ext := filepath.Ext(name)
	detail := strings.TrimPrefix(ext, ".")
	add := func(h FileHit) { r.Programs = append(r.Programs, h) }
	switch {
	case ext == ".dll":
		if size > MaxDLL {
			r.incomplete(rp + " is larger than 64 MB: not read")
			return 0, nil
		}
		b, ok, err := s.read(p, rp)
		if err != nil || !ok {
			return 0, err
		}
		return 0, s.dll(rp, b)
	case programExt[ext] != "":
		add(FileHit{Rel: rp, Kind: "program", Detail: detail})
	case scriptExt[ext], shortcutExt[ext]:
		h, err := await(s.ctx, func() FileHit { return script(p, rp) })
		if err != nil {
			return 0, err
		}
		if shortcutExt[ext] {
			h.Kind = "shortcut"
		}
		add(h)
	case nativeExt[ext]:
		add(FileHit{Rel: rp, Kind: "native", Detail: detail})
	case ext == ".xml" && textDir(rp) != "":
		if size > maxXMLFile || s.xml+size > maxXMLTotal {
			r.incomplete("XML too large to read for links: " + rp)
			return 0, nil
		}
		b, ok, err := s.read(p, rp)
		if err != nil {
			return 0, err
		}
		if ok {
			r.xmlTexts(b, rp, textDir(rp))
		}
		return size, nil
	// Headers are read for unknown extensions and for media outside their usual folders:
	// opening every texture made a first scan nine times slower (18 §2).
	case !contentExt[ext] || !inContentDir(rp) && mediaExt(ext):
		k, err := await(s.ctx, func() string { return header(p) })
		if err != nil {
			return 0, err
		}
		switch {
		case k == "pe" && mediaExt(ext):
			add(FileHit{Rel: rp, Kind: "disguised", Detail: detail})
		case k == "pe" && (strings.Contains(name, ".dll") || strings.Contains(name, ".exe") || backupExt[ext]):
			add(FileHit{Rel: rp, Kind: "copy", Detail: "a renamed program or DLL (a backup)"})
		case k == "pe":
			add(FileHit{Rel: rp, Kind: "program", Detail: detail})
		case k != "":
			add(FileHit{Rel: rp, Kind: k, Detail: detail})
		}
	}
	return 0, nil
}

// read is the file's content; false when it cannot be read (the report says so).
func (s *modScan) read(p, rp string) ([]byte, bool, error) {
	type result struct {
		b   []byte
		err error
	}
	res, err := await(s.ctx, func() result {
		b, err := readChunks(s.ctx, p)
		return result{b, err}
	})
	if err != nil {
		return nil, false, err
	}
	if s.ctx.Err() != nil {
		return nil, false, s.ctx.Err()
	}
	if res.err != nil {
		s.r.incomplete("unreadable: " + rp)
		return nil, false, nil
	}
	return res.b, true, nil
}

// dll rates one DLL's content: from the cache by SHA-256, or scanned now.
func (s *modScan) dll(rp string, b []byte) error {
	var d *DLL
	if s.c != nil {
		if x, ok := s.c.DLL(sha256Hex(b)); ok {
			d = x
		}
	}
	if d == nil {
		x, err := await(s.ctx, func() *DLL { return scanDepth(s.ctx, b, 0) })
		if err != nil {
			return err
		}
		if x == nil {
			return s.ctx.Err()
		}
		d = x
		if s.c != nil {
			s.c.PutDLL(d)
		}
	}
	s.r.DLLs = append(s.r.DLLs, FileDLL{Rel: rp, SHA256: d.SHA256})
	s.r.dlls = append(s.r.dlls, d)
	return nil
}

// readChunks is os.ReadFile that stops between chunks once ctx ends.
func readChunks(ctx context.Context, p string) ([]byte, error) {
	readHook(p)
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, 0, 512)
	if fi, err := f.Stat(); err == nil && fi.Size() <= MaxDLL {
		b = make([]byte, 0, fi.Size()+1) // +1: the last read finds the end
	}
	const chunk = 1 << 20
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(b) == cap(b) {
			b = append(b, 0)[:len(b)]
		}
		n, err := f.Read(b[len(b):min(cap(b), len(b)+chunk)])
		b = b[:len(b)+n]
		if err == io.EOF {
			return b, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
