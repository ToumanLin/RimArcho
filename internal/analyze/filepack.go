package analyze

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/ToumanLin/RimArcho/internal/content"
)

// FileCache keeps one pack per Mod: the XML files a check read from it, so that the next
// check opens one file per enabled Mod instead of each of its Def and patch files. Opening
// is what a slow check waits for (#34, 1.2.1: 8,900 Def files a check at the median, 11.6 ms
// each on an SSD where they were slow). What a pack holds is this package's (filePacks).
type FileCache interface {
	// LoadPack returns the pack stored for an instance (nil: none).
	LoadPack(instance string) []byte
	// SavePack replaces it; best effort.
	SavePack(instance string, b []byte)
}

// packMagic starts every pack; its digit changes with the format.
const packMagic = "RAFP1"

// packRacy: a file changed this recently is not packed. A second change within the clock's
// step could keep its size and time.
const packRacy = 2 * time.Second

// packWriters is how many packs a run writes at once, beside the Harmony layer.
const packWriters = 4

// Files are small (10 KB) and many: the fastest level, one block at a time, and frames
// with a checksum, so a damaged file is read from the Mod again.
var (
	packEnc = sync.OnceValue(func() *zstd.Encoder {
		e, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedFastest), zstd.WithEncoderCRC(true), zstd.WithLowerEncoderMem(true), zstd.WithWindowSize(256<<10))
		if err != nil {
			panic(err) // the options are constants
		}
		return e
	})
	packDec = sync.OnceValue(func() *zstd.Decoder {
		d, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(0), zstd.WithDecoderLowmem(true), zstd.WithDecoderMaxMemory(256<<20))
		if err != nil {
			panic(err)
		}
		return d
	})
)

// packBuf holds keep's buffers.
var packBuf = sync.Pool{New: func() any { return new([]byte) }}

// packedFile is one file of a pack: valid while the folder's listing gives the same size
// and time.
type packedFile struct {
	size, mtime int64
	z           []byte // zstd
}

// modPack is an enabled Mod's pack during a run.
type modPack struct {
	m     *Mod
	mu    sync.Mutex
	files map[string]packedFile // by Rel
	dirty bool
}

// filePacks are the packs of a run's enabled Mods. A stored file is used only when the
// Mod's snapshot (its semantic files' content, as the last scan read it) and the file's size
// and time in the listing are what they were when it was packed: a change that a scan saw,
// with or without a new time, and one that no scan saw yet both read the file again.
type filePacks struct {
	cache FileCache
	start time.Time
	mods  map[string]*modPack
	mu    sync.RWMutex
	paths map[string]packRef // the listed files of its Mods, by absolute path
}

type packRef struct {
	p     *modPack
	asset content.Asset
}

// newPacks are the packs of the Mods, not read yet (load); nil without a cache.
func newPacks(c FileCache, mods []*Mod, start time.Time) *filePacks {
	if c == nil {
		return nil
	}
	ps := &filePacks{cache: c, start: start, mods: map[string]*modPack{}, paths: map[string]packRef{}}
	for _, m := range mods {
		if len(m.SnapHash) > 0 {
			ps.mods[m.Instance] = &modPack{m: m, files: map[string]packedFile{}}
		}
	}
	return ps
}

// load reads the packs, readers at once. They stay compressed in memory, a tenth to a fifth
// of the files.
func (ps *filePacks) load(readers int) {
	if ps == nil {
		return
	}
	all := slices.Collect(maps.Values(ps.mods))
	each(len(all), readers, func(i int) {
		if fs, ok := decodePack(ps.cache.LoadPack(all[i].m.Instance), all[i].m.SnapHash); ok {
			all[i].files = fs
		}
	})
}

// each calls f(0) to f(n-1) on at most workers goroutines and waits for them.
func each(n, workers int, f func(i int)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(max(workers, 1), n) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				f(i)
			}
		}()
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

// list names files of m that its pack may answer for.
func (ps *filePacks) list(m *Mod, as []content.Asset) {
	if ps == nil {
		return
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	p := ps.mods[m.Instance]
	if p == nil {
		return
	}
	for _, a := range as {
		if a.MTime != 0 {
			ps.paths[a.Path] = packRef{p, a}
		}
	}
}

func (ps *filePacks) ref(path string) (packRef, bool) {
	if ps == nil {
		return packRef{}, false
	}
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	r, ok := ps.paths[path]
	return r, ok
}

// get returns the file's content from its Mod's pack.
func (ps *filePacks) get(path string) ([]byte, bool) {
	r, ok := ps.ref(path)
	if !ok {
		return nil, false
	}
	r.p.mu.Lock()
	f, ok := r.p.files[r.asset.Rel]
	r.p.mu.Unlock()
	if !ok {
		return nil, false
	}
	return f.content(r.asset)
}

// content is the file's content, if it is still the one the listing names.
func (f packedFile) content(as content.Asset) ([]byte, bool) {
	if f.size != as.Size || f.mtime != as.MTime {
		return nil, false
	}
	b, err := packDec().DecodeAll(f.z, make([]byte, 0, f.size))
	if err != nil || int64(len(b)) != f.size {
		return nil, false
	}
	return b, true
}

// Pack is one Mod's stored files, for a reader outside a run (the log's reference index).
type Pack struct{ files map[string]packedFile }

// OpenPack reads an instance's pack; nil when there is none for this snapshot of it.
func OpenPack(c FileCache, instance string, snap []byte) *Pack {
	if len(snap) == 0 {
		return nil
	}
	fs, ok := decodePack(c.LoadPack(instance), snap)
	if !ok {
		return nil
	}
	return &Pack{fs}
}

// Read returns a file's content under the rule a check reads it by (filePacks): the same
// size and time in the listing. False: read the file itself.
func (p *Pack) Read(as content.Asset) ([]byte, bool) {
	if p == nil || as.MTime == 0 {
		return nil, false
	}
	f, ok := p.files[as.Rel]
	if !ok {
		return nil, false
	}
	return f.content(as)
}

// keep stores a file just read for the next check.
func (ps *filePacks) keep(path string, b []byte) {
	r, ok := ps.ref(path)
	if !ok || int64(len(b)) != r.asset.Size || r.asset.MTime > ps.start.Add(-packRacy).UnixNano() {
		return
	}
	// the frame in memory of its own size: EncodeAll makes room for the whole file, and all
	// packs stay in memory until the document they were read into is done (18 §2)
	buf := packBuf.Get().(*[]byte)
	*buf = packEnc().EncodeAll(b, (*buf)[:0])
	z := bytes.Clone(*buf)
	packBuf.Put(buf)
	r.p.mu.Lock()
	r.p.files[r.asset.Rel] = packedFile{size: r.asset.Size, mtime: r.asset.MTime, z: z}
	r.p.dirty = true
	r.p.mu.Unlock()
}

// save writes the packs that gained a file, and lets all of them go. Files of load folders
// this list does not use stay in the pack: they hold for the same snapshot.
func (ps *filePacks) save() {
	if ps == nil {
		return
	}
	var todo []*modPack
	for _, p := range ps.mods {
		if p.dirty {
			todo = append(todo, p)
		}
	}
	each(len(todo), packWriters, func(i int) {
		p := todo[i]
		ps.cache.SavePack(p.m.Instance, encodePack(p.m.SnapHash, p.files))
		p.files = nil
	})
	ps.mu.Lock() // the disabled Mods' job may still ask for its files
	ps.mods, ps.paths = nil, nil
	ps.mu.Unlock()
}

// A pack is packMagic, the CRC-32 and length of its index, the index and the files' frames
// one after another. The index is the snapshot hash and per file its path, size, time and
// frame length, as uvarints and length-prefixed strings.
func encodePack(snap []byte, files map[string]packedFile) []byte {
	var ix []byte
	str := func(s string) {
		ix = binary.AppendUvarint(ix, uint64(len(s)))
		ix = append(ix, s...)
	}
	str(string(snap))
	ix = binary.AppendUvarint(ix, uint64(len(files)))
	n := 0
	order := make([]string, 0, len(files))
	for rel, f := range files {
		order = append(order, rel)
		str(rel)
		ix = binary.AppendUvarint(ix, uint64(f.size))
		ix = binary.AppendVarint(ix, f.mtime)
		ix = binary.AppendUvarint(ix, uint64(len(f.z)))
		n += len(f.z)
	}
	b := make([]byte, 0, len(packMagic)+8+len(ix)+n)
	b = append(b, packMagic...)
	b = binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(ix))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(ix)))
	b = append(b, ix...)
	for _, rel := range order {
		b = append(b, files[rel].z...)
	}
	return b
}

// decodePack reads a pack's index; false when it is damaged, of another format or of
// another snapshot. The frames stay parts of b.
func decodePack(b, snap []byte) (map[string]packedFile, bool) {
	b, ok := bytes.CutPrefix(b, []byte(packMagic))
	if !ok || len(b) < 8 {
		return nil, false
	}
	sum, n := binary.LittleEndian.Uint32(b), uint64(binary.LittleEndian.Uint32(b[4:]))
	b = b[8:]
	if n > uint64(len(b)) || crc32.ChecksumIEEE(b[:n]) != sum {
		return nil, false
	}
	ix, data := b[:n], b[n:]
	bad := false
	num := func() uint64 {
		v, k := binary.Uvarint(ix)
		if k <= 0 {
			bad, ix = true, nil
			return 0
		}
		ix = ix[k:]
		return v
	}
	str := func() []byte {
		l := num()
		if l > uint64(len(ix)) {
			bad = true
			return nil
		}
		s := ix[:l]
		ix = ix[l:]
		return s
	}
	if !bytes.Equal(str(), snap) {
		return nil, false
	}
	files := map[string]packedFile{}
	for count := num(); count > 0 && !bad; count-- {
		rel := string(str())
		f := packedFile{size: int64(num())}
		t, k := binary.Varint(ix)
		if k <= 0 {
			return nil, false
		}
		ix = ix[k:]
		f.mtime = t
		l := num()
		if bad || l > uint64(len(data)) || f.size < 0 {
			return nil, false
		}
		f.z, data = data[:l:l], data[l:]
		files[rel] = f
	}
	return files, !bad
}
