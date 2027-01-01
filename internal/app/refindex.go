package app

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The reference index (06 §5): which effective Defs/ and Patches/ files of an enabled
// set mention which names, the way a def is referenced. A "Could not resolve
// cross-reference" cluster asks which enabled mods want the missing def; without the index
// that meant listing and reading every file of every enabled mod for every new log (5,750
// files, 77 MB for 485 mods). The index is built once per enabled set and game version — in
// the background after a check (RefBuilds), or by the first lookup that finds none — and stored
// in <data>/cache/refindex/. A lookup reads only the files whose entries match a name's hash.
// A new set takes over the unchanged mods' part of the newest index: enabling one mod reads
// that mod's files, not everyone's (18 §2). What the check just read comes from its packs
// (filePackDir), not from the Mod's files again.

// maxRefName bounds the text looked up: def names are short, element text can be long.
const maxRefName = 200

// refIndexVersion invalidates stored indexes when the tokens or the format change.
const refIndexVersion = 3 // 2: Class="…" attribute values; 3: the mods' stamps

// refIndexKeep is how many indexes (enabled sets) stay on disk.
const refIndexKeep = 8

// refTokens calls fn with every piece of text that could be a def reference, in order: the
// text between a '>' and the next '<' (<thingDef>X</thingDef>, <li>X</li>) and a tag name up
// to the next '>' (<X>1</X> in ThingDefCountClass lists such as costList), with the offset
// of the '>' or '<' it starts at; and a Class="…" attribute value in a tag (<li
// Class="NS.T"/>), the class a missing-type error names (06 §2).
func refTokens(b []byte, fn func(tok []byte, at int)) {
	prev := 0 // just after the previous '<'
	for {
		k := bytes.IndexByte(b[prev:], '<')
		if k < 0 {
			return
		}
		k += prev
		if j := bytes.LastIndexByte(b[prev:k], '>'); j >= 0 && prev+j+1 < k && k-(prev+j+1) <= maxRefName {
			fn(b[prev+j+1:k], prev+j)
		}
		if m := bytes.IndexByte(b[k+1:], '>'); m > 0 && m <= maxRefName {
			tag := b[k+1 : k+1+m]
			fn(tag, k)
			if v := classAttr(tag); v != nil {
				fn(v, k)
			}
		}
		prev = k + 1
	}
}

var classAttrTag = []byte(`Class="`)

// classAttr is the value of a tag's Class="…" attribute (nil without one).
func classAttr(tag []byte) []byte {
	for off := 0; ; {
		i := bytes.Index(tag[off:], classAttrTag)
		if i < 0 {
			return nil
		}
		i += off
		v := i + len(classAttrTag)
		if i > 0 && xmlSpace(tag[i-1]) {
			if e := bytes.IndexByte(tag[v:], '"'); e > 0 {
				return tag[v : v+e]
			}
			return nil
		}
		off = v
	}
}

// refScan reports the first line on which each wanted name appears as a reference (see
// refTokens). want maps a name to the index found is called with, once per name.
func refScan(b []byte, want map[string]int, found func(i, line int)) {
	var seen map[int]bool
	at, line := 0, 1 // line of byte offset at
	refTokens(b, func(tok []byte, p int) {
		i, ok := want[string(tok)]
		if !ok || seen[i] {
			return
		}
		if seen == nil {
			seen = map[int]bool{}
		}
		seen[i] = true
		line += bytes.Count(b[at:p], []byte{'\n'})
		at = p
		found(i, line)
	})
}

// indexable: a def name has no white space (the log's name is \S+).
func indexable(tok []byte) bool { return !bytes.ContainsAny(tok, " \t\r\n") }

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

func refHash(tok []byte) uint32 { return crc32.Checksum(tok, castagnoli) }

type refFile struct{ Inst, Rel, Path string }

type refIndex struct {
	key   string
	mods  []refMod // in the order of their files
	files []refFile
	ents  []uint64 // hash<<32 | file, sorted
	built bool     // by this process just now, not read from the disk
	read  int      // files read for that
}

// refMod is one mod's part of an index: its next n files. An index of another set with the
// same stamp holds the same entries for them.
type refMod struct {
	stamp string
	n     int
}

// filesWith returns the files that may mention name (the hash matches: read them to be sure).
func (x *refIndex) filesWith(name string) []int {
	h := uint64(refHash([]byte(name))) << 32
	i := sort.Search(len(x.ents), func(i int) bool { return x.ents[i] >= h })
	var out []int
	for ; i < len(x.ents) && x.ents[i]&^0xffffffff == h; i++ {
		out = append(out, int(x.ents[i]&0xffffffff))
	}
	return out
}

// refMods are the enabled mods of st with their declarations loaded.
func (a *App) refMods(st *LoadoutState) ([]*store.Mod, error) {
	var mods []*store.Mod
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil {
			mods = append(mods, m)
		}
	}
	return mods, a.Store.LoadDecls(mods)
}

// refIndexKey names an enabled set's index: the game version and each enabled mod's
// instance, snapshot and folder (LoadFolders conditions depend on the set, not its order).
func refIndexKey(st *LoadoutState, mods []*store.Mod) string {
	var l []string
	for _, m := range mods {
		l = append(l, fmt.Sprintf("%s %d %s", m.ID, m.SnapID, st.Ix.ModDir(m)))
	}
	sort.Strings(l)
	h := sha1.New()
	fmt.Fprintf(h, "v%d|%s", refIndexVersion, st.GameMM())
	for _, s := range l {
		fmt.Fprintf(h, "|%s", s)
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:20]
}

// refStamp names what a mod's files in an index depend on: the mod's snapshot and folder, as
// in refIndexKey, and the load folders that this set and game version give it.
func refStamp(m *store.Mod, dir string, folders []string) string {
	h := sha1.New()
	fmt.Fprintf(h, "%s %d %q %q", m.ID, m.SnapID, dir, folders)
	return string(h.Sum(nil))
}

func (a *App) refIndexDir() string { return a.cacheDir("refindex") }

// RefIndex returns the reference index of st's enabled set: from disk (about 10 ms for 485
// mods), or built now and stored, by one process at a time (awaitRefIndex, whose
// ErrRefIndexBuilding it passes on). It is not kept in memory (~5 MB).
func (a *App) RefIndex(st *LoadoutState) (*refIndex, error) {
	mods, err := a.refMods(st)
	if err != nil {
		return nil, err
	}
	key := refIndexKey(st, mods)
	path := filepath.Join(a.refIndexDir(), key+".idx")
	if x, err := readRefIndex(path, key); err == nil {
		return x, nil
	}
	x, release, err := a.awaitRefIndex(path, key)
	if x != nil || err != nil {
		return x, err
	}
	defer release()
	src := refSource{workers: 8, stop: a.Refs.isClosed}
	if a.Background > 0 {
		src.workers = min(8, 2*a.Background)
	}
	if packs := a.filePacks(); packs != nil {
		packs.db.write = false // the check's own: read only
		defer packs.close()
		src.packs = packs
	}
	if x = buildRefIndex(st, key, mods, a.newestRefIndex(), src); x == nil {
		return nil, ErrRefIndexBuilding
	}
	a.writeRefIndex(path, x) // best effort: a failed write only costs the next build
	return x, nil
}

// refSource is how a build reads the Mods' files.
type refSource struct {
	packs   analyze.FileCache // what the last check read (nil: none)
	workers int
	stop    func() bool // the program closes: give the build up
}

// refRead is one file a build reads: its place in the index, its Mod and its listing.
type refRead struct {
	at int
	m  *store.Mod
	as content.Asset
}

// newestRefIndex is the index written last, of whichever set; nil without a usable one.
func (a *App) newestRefIndex() *refIndex {
	fs := refIndexFiles(a.refIndexDir())
	if len(fs) == 0 {
		return nil
	}
	x, err := readRefIndex(fs[0], "")
	if err != nil {
		return nil
	}
	return x
}

// buildRefIndex indexes the enabled mods' effective Defs/ and Patches/ XML files. What old
// (nil: none) holds for a mod under the same stamp is taken from it; the other mods' files
// are listed and read. Nil when src.stop ended it.
func buildRefIndex(st *LoadoutState, key string, mods []*store.Mod, old *refIndex, src refSource) *refIndex {
	active := map[string]bool{}
	for _, m := range mods {
		active[strings.TrimSuffix(strings.ToLower(m.PackageID), "_steam")] = true
	}
	type part struct{ from, n int }
	have := map[string]part{}
	var moved []int32 // a file of old → its place here, -1 when it is not taken over
	if old != nil {
		at := 0
		for _, m := range old.mods {
			if m.stamp != "" {
				have[m.stamp] = part{at, m.n}
			}
			at += m.n
		}
		moved = slices.Repeat([]int32{-1}, len(old.files))
	}
	x := &refIndex{key: key, built: true}
	var read []refRead // the files to read
	for _, m := range mods {
		dir := st.Ix.ModDir(m)
		r := content.Resolve(dir, m.Decl().LoadFolders, st.GameMM(), func(p string) bool { return active[strings.TrimSuffix(strings.ToLower(p), "_steam")] })
		stamp, at := refStamp(m, dir, r.Folders), len(x.files)
		if p, ok := have[stamp]; ok {
			delete(have, stamp) // a file of old goes to one place
			for i := range p.n {
				moved[p.from+i] = int32(at + i)
			}
			x.files = append(x.files, old.files[p.from:p.from+p.n]...)
		} else {
			for _, sub := range []string{"Defs", "Patches"} {
				for _, as := range content.Assets(dir, r.Folders, sub) {
					read = append(read, refRead{len(x.files), m, as})
					x.files = append(x.files, refFile{m.ID, as.Rel, as.Path})
				}
			}
		}
		x.mods = append(x.mods, refMod{stamp, len(x.files) - at})
	}
	x.read = len(read)
	fresh, failed, ok := readRefEntries(read, src)
	if !ok {
		return nil
	}
	// a file that could not be read (held by another program) is read again next time
	at := 0
	for i, m := range x.mods {
		if slices.ContainsFunc(failed, func(f int) bool { return f >= at && f < at+m.n }) {
			x.mods[i].stamp = ""
		}
		at += m.n
	}
	if old == nil {
		x.ents = fresh
		return x
	}
	kept := make([]uint64, 0, len(old.ents)+len(fresh))
	for _, e := range old.ents {
		if to := moved[uint32(e)]; to >= 0 {
			kept = append(kept, e&^0xffffffff|uint64(to))
		}
	}
	if !slices.IsSorted(kept) { // the mods changed places
		slices.Sort(kept)
	}
	x.ents = mergeSorted(kept, fresh)
	return x
}

// mergeSorted merges two sorted lists.
func mergeSorted(a, b []uint64) []uint64 {
	if len(b) == 0 {
		return a
	}
	out := make([]uint64, 0, len(a)+len(b))
	for len(a) > 0 && len(b) > 0 {
		if a[0] <= b[0] {
			out, a = append(out, a[0]), a[1:]
		} else {
			out, b = append(out, b[0]), b[1:]
		}
	}
	return append(append(out, a...), b...)
}

// readRefEntries reads the files (src.workers at a time), from their Mod's pack where it
// holds them as they are now, and returns the hash of each indexable token per file, sorted,
// and the places it could not read; ok false when src.stop ended it.
func readRefEntries(read []refRead, src refSource) (ents []uint64, failed []int, ok bool) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	type job struct {
		refRead
		pack *analyze.Pack
	}
	next := make(chan job)
	for range min(max(src.workers, 1), len(read)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			seen := map[uint32]bool{}
			var mine []uint64
			for j := range next {
				i := j.at
				b, packed := j.pack.Read(j.as)
				if !packed {
					var err error
					if b, err = refReadFile(j.as.Path); err != nil {
						mu.Lock()
						failed = append(failed, i)
						mu.Unlock()
						continue
					}
				}
				clear(seen)
				refTokens(b, func(tok []byte, _ int) {
					if !indexable(tok) {
						return
					}
					if h := refHash(tok); !seen[h] {
						seen[h] = true
						mine = append(mine, uint64(h)<<32|uint64(i))
					}
				})
			}
			mu.Lock()
			ents = append(ents, mine...)
			mu.Unlock()
		}()
	}
	// one pack at a time: a Mod's files follow each other, and the pack goes with them
	var pack *analyze.Pack
	ok = true
	for i, r := range read {
		if src.stop != nil && src.stop() {
			ok = false
			break
		}
		if src.packs != nil && (i == 0 || read[i-1].m != r.m) {
			pack = analyze.OpenPack(src.packs, r.m.ID, r.m.SnapHash)
		}
		next <- job{r, pack}
	}
	close(next)
	wg.Wait()
	slices.Sort(ents)
	return ents, failed, ok
}

// refReadFile is os.ReadFile (tests count the files a build opens).
var refReadFile = os.ReadFile

const refMagic = "RAREFIDX"

func (a *App) writeRefIndex(path string, x *refIndex) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "*.tmp")
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(tmp, 1<<20)
	var buf [binary.MaxVarintLen64]byte
	uv := func(n uint64) { w.Write(buf[:binary.PutUvarint(buf[:], n)]) }
	str := func(s string) { uv(uint64(len(s))); w.WriteString(s) }
	w.WriteString(refMagic)
	uv(refIndexVersion)
	str(x.key)
	uv(uint64(len(x.mods)))
	for _, m := range x.mods {
		str(m.stamp)
		uv(uint64(m.n))
	}
	uv(uint64(len(x.files)))
	for _, f := range x.files {
		str(f.Inst)
		str(f.Rel)
		str(f.Path)
	}
	uv(uint64(len(x.ents)))
	for _, e := range x.ents {
		binary.LittleEndian.PutUint64(buf[:8], e)
		w.Write(buf[:8])
	}
	err = w.Flush()
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	a.pruneRefIndexes(path)
	return nil
}

// refIndexFiles are the index files in dir, the newest first.
func refIndexFiles(dir string) []string {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	type f struct {
		path string
		mod  int64
	}
	var fs []f
	for _, e := range es {
		if fi, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".idx") {
			fs = append(fs, f{filepath.Join(dir, e.Name()), fi.ModTime().UnixNano()})
		}
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].mod > fs[j].mod })
	out := make([]string, len(fs))
	for i := range fs {
		out[i] = fs[i].path
	}
	return out
}

// pruneRefIndexes keeps the refIndexKeep newest indexes, keep among them.
func (a *App) pruneRefIndexes(keep string) {
	fs := slices.DeleteFunc(refIndexFiles(filepath.Dir(keep)), func(p string) bool { return p == keep })
	for i := refIndexKeep - 1; i < len(fs); i++ {
		os.Remove(fs[i])
	}
}

var errRefIndex = errors.New("reference index: bad file")

// readRefIndex reads an index file; key "" takes any set's.
func readRefIndex(path, key string) (*refIndex, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r := bytes.NewReader(b)
	magic := make([]byte, len(refMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != refMagic {
		return nil, errRefIndex
	}
	bad := false
	uv := func() uint64 {
		n, err := binary.ReadUvarint(r)
		if err != nil {
			bad = true
		}
		return n
	}
	str := func() string {
		n := uv()
		if bad || n > uint64(r.Len()) {
			bad = true
			return ""
		}
		s := make([]byte, n)
		io.ReadFull(r, s)
		return string(s)
	}
	version, stored := uv(), str()
	if version != refIndexVersion || key != "" && stored != key || bad {
		return nil, errRefIndex
	}
	x := &refIndex{key: stored}
	n := uv()
	if bad || n > uint64(r.Len()) {
		return nil, errRefIndex
	}
	x.mods = make([]refMod, n)
	total := uint64(0)
	for i := range x.mods {
		stamp, files := str(), uv()
		if bad || files > uint64(r.Len()) {
			return nil, errRefIndex
		}
		x.mods[i] = refMod{stamp, int(files)}
		total += files
	}
	if n = uv(); bad || n > uint64(r.Len()) || n != total {
		return nil, errRefIndex
	}
	x.files = make([]refFile, n)
	for i := range x.files {
		x.files[i] = refFile{str(), str(), str()}
	}
	m := uv()
	if bad || m*8 != uint64(r.Len()) {
		return nil, errRefIndex
	}
	rest := b[len(b)-r.Len():]
	x.ents = make([]uint64, m)
	for i := range x.ents {
		x.ents[i] = binary.LittleEndian.Uint64(rest[i*8:])
		if uint64(uint32(x.ents[i])) >= n {
			return nil, errRefIndex
		}
	}
	return x, nil
}

func xmlSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }
