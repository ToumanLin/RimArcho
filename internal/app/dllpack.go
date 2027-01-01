package app

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/harmony"
)

// dllPack is the Harmony fact cache of checks (analyze.AssemblyCache and DLLSums, 05 §5.3):
// one file, <data>/cache/harmony/facts.pack, with the facts of each DLL content and skip
// flag, and the sum of each DLL as its folder's listing gave it. A check reads it once and
// writes it once at its end (save), when it added or refreshed an entry. Earlier versions
// kept a JSON file per DLL: opening those, and every DLL for its sum, was most of the
// Harmony layer of a slow check whose DLLs were all cached (#34). Those files move into the
// pack when read and age out by asmCache's rules.
type dllPack struct {
	c     *asmCache // the folder, and the files of earlier versions
	once  sync.Once
	mu    sync.Mutex
	facts map[string]packEntry // AssemblyCacheKey → zstd JSON
	sums  map[string]packEntry // dllSumKey → the SHA-256 sum
	dirty bool
	now   time.Time
}

// packEntry is one value and when a check last used it (Unix seconds).
type packEntry struct {
	used  int64
	value []byte
}

const (
	dllPackFile  = "facts.pack"
	dllPackMagic = "RADP1" // its digit changes with the format
)

var (
	dllEnc = sync.OnceValue(func() *zstd.Encoder {
		e, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedFastest), zstd.WithLowerEncoderMem(true), zstd.WithWindowSize(256<<10))
		if err != nil {
			panic(err) // the options are constants
		}
		return e
	})
	dllDec = sync.OnceValue(func() *zstd.Decoder {
		d, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(0), zstd.WithDecoderLowmem(true), zstd.WithDecoderMaxMemory(256<<20))
		if err != nil {
			panic(err)
		}
		return d
	})
)

func (a *App) assemblyCache() *dllPack {
	if a.Home == "" {
		return nil
	}
	return &dllPack{c: &asmCache{dir: a.cacheDir("harmony"), used: map[string]bool{dllPackFile: true}}, now: time.Now()}
}

// load reads the pack: dllPackMagic, the CRC-32 of the rest, then the facts and the sums,
// each a count and per entry its key, last use and value. A damaged pack is an empty one.
func (c *dllPack) load() {
	c.facts, c.sums = map[string]packEntry{}, map[string]packEntry{}
	b, err := os.ReadFile(filepath.Join(c.c.dir, dllPackFile))
	if err != nil {
		return
	}
	b, ok := bytes.CutPrefix(b, []byte(dllPackMagic))
	if !ok || len(b) < 4 || crc32.ChecksumIEEE(b[4:]) != binary.LittleEndian.Uint32(b) {
		return
	}
	b = b[4:]
	bad := false
	num := func() uint64 {
		v, k := binary.Uvarint(b)
		if k <= 0 {
			bad, b = true, nil
			return 0
		}
		b = b[k:]
		return v
	}
	str := func() []byte {
		n := num()
		if n > uint64(len(b)) {
			bad, b = true, nil
			return nil
		}
		s := b[:n:n]
		b = b[n:]
		return s
	}
	for _, m := range []map[string]packEntry{c.facts, c.sums} {
		for n := num(); n > 0 && !bad; n-- {
			k := string(str())
			e := packEntry{used: int64(num())}
			e.value = str()
			if !bad {
				m[k] = e
			}
		}
	}
}

// get returns m's value under k and marks it used.
func (c *dllPack) get(m *map[string]packEntry, k string) ([]byte, bool) {
	c.once.Do(c.load)
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := (*m)[k]
	if ok && c.now.Sub(time.Unix(e.used, 0)) > asmCacheTouch {
		e.used = c.now.Unix()
		(*m)[k] = e
		c.dirty = true
	}
	return e.value, ok
}

func (c *dllPack) put(m *map[string]packEntry, k string, v []byte) {
	c.once.Do(c.load)
	c.mu.Lock()
	(*m)[k] = packEntry{used: c.now.Unix(), value: v}
	c.dirty = true
	c.mu.Unlock()
}

// Get implements analyze.AssemblyCache.
func (c *dllPack) Get(key string) (*harmony.Assembly, bool) {
	if z, ok := c.get(&c.facts, key); ok {
		var asm harmony.Assembly
		if b, err := dllDec().DecodeAll(z, nil); err == nil && json.Unmarshal(b, &asm) == nil {
			return &asm, true
		}
		return nil, false
	}
	asm, ok := c.c.Get(key) // a file of an earlier version: into the pack
	if ok {
		c.Put(key, asm)
	}
	return asm, ok
}

// Put implements analyze.AssemblyCache; the pack is written when the check ends (save).
func (c *dllPack) Put(key string, asm *harmony.Assembly) {
	if b, err := json.Marshal(asm); err == nil {
		c.put(&c.facts, key, dllEnc().EncodeAll(b, nil))
	}
}

// xmlCodeKey names what the broken reference check takes from a DLL; its number changes
// with dotnet.XMLCode.Encode or what it reads.
func xmlCodeKey(sum string) string { return "xml1-" + sum }

// XMLCode implements analyze.XMLCodeCache.
func (c *dllPack) XMLCode(sum string) (string, bool) {
	z, ok := c.get(&c.facts, xmlCodeKey(sum))
	if !ok {
		return "", false
	}
	b, err := dllDec().DecodeAll(z, nil)
	return string(b), err == nil
}

// PutXMLCode implements analyze.XMLCodeCache.
func (c *dllPack) PutXMLCode(sum, code string) {
	c.put(&c.facts, xmlCodeKey(sum), dllEnc().EncodeAll([]byte(code), nil))
}

// dllSumKey names a DLL as its folder's listing gives it.
func dllSumKey(f analyze.DLLFile) string {
	b := binary.AppendVarint(binary.AppendVarint(nil, f.Size), f.MTime)
	return f.Instance + "\x00" + f.Rel + "\x00" + hex.EncodeToString(f.Snap) + "\x00" + string(b)
}

// Sum implements analyze.DLLSums.
func (c *dllPack) Sum(f analyze.DLLFile) (string, bool) {
	b, ok := c.get(&c.sums, dllSumKey(f))
	return string(b), ok
}

// PutSum implements analyze.DLLSums.
func (c *dllPack) PutSum(f analyze.DLLFile, sum string) { c.put(&c.sums, dllSumKey(f), []byte(sum)) }

// save writes the pack when the check changed it, without the entries nothing used for
// asmCacheUnused; then it prunes the files of earlier versions. Two checks at once: the last
// to end writes, and a later check reads the other's new DLLs again.
func (c *dllPack) save() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dirty {
		b := append([]byte(dllPackMagic), 0, 0, 0, 0)
		for _, m := range []map[string]packEntry{c.facts, c.sums} {
			for k, e := range m {
				if c.now.Sub(time.Unix(e.used, 0)) > asmCacheUnused {
					delete(m, k)
				}
			}
			b = binary.AppendUvarint(b, uint64(len(m)))
			for k, e := range m {
				b = binary.AppendUvarint(b, uint64(len(k)))
				b = append(b, k...)
				b = binary.AppendUvarint(b, uint64(e.used))
				b = binary.AppendUvarint(b, uint64(len(e.value)))
				b = append(b, e.value...)
			}
		}
		n := len(dllPackMagic)
		binary.LittleEndian.PutUint32(b[n:], crc32.ChecksumIEEE(b[n+4:]))
		c.c.writeFile(dllPackFile, b)
		c.dirty = false
	}
	c.c.prune()
}
