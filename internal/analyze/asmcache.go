package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strconv"
	"time"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/harmony"
)

// AssemblyCache keeps the Harmony facts of DLLs by content (05 §5.3). They depend only on
// a DLL's bytes and its skip flag (harmony.Read reads no other file), so a check takes them
// from the cache when the same DLL was read before, by any Mod and any list. Reading and
// decompiling every DLL was most of a repeated check's CPU time (18 §2). The app keeps it
// in <data>/cache/harmony/.
type AssemblyCache interface {
	// Get returns the facts stored under key, if any.
	Get(key string) (*harmony.Assembly, bool)
	// Put stores the facts of a DLL just read; best effort.
	Put(key string, a *harmony.Assembly)
}

// DLLSums is an AssemblyCache that also remembers each DLL's SHA-256 sum by what a folder's
// listing says about it. A DLL listed as before (its Mod's snapshot, which has the content of
// its DLLs as the last scan read it, its size and its time) is then not opened: with nine
// tenths of its DLLs cached, the Harmony layer of a slow check still took 8.3 s at the
// median to open them all for their sums (#34, 1.2.1).
type DLLSums interface {
	Sum(f DLLFile) (sum string, ok bool)
	PutSum(f DLLFile, sum string)
}

// DLLFile is a DLL as its folder's listing gives it.
type DLLFile struct {
	Instance, Rel string
	Snap          []byte // the Mod's snapshot hash
	Size, MTime   int64
}

// dllFile is a's DLLFile; false when the listing or the scan does not say enough, or the
// file is too new to trust its time (packRacy).
func dllFile(m *Mod, a content.Asset, now time.Time) (DLLFile, bool) {
	return DLLFile{m.Instance, a.Rel, m.SnapHash, a.Size, a.MTime},
		len(m.SnapHash) > 0 && a.MTime != 0 && a.MTime <= now.Add(-packRacy).UnixNano()
}

// AsmCacheVersion is part of every key: it changes when harmony.Read's output changes
// without analyze.Version.
const AsmCacheVersion = 1

// readDLL reads a DLL's Harmony facts (tests count the reads).
var readDLL = harmony.Read

// readDLLFile reads a DLL for its sum (tests count the reads).
var readDLLFile = os.ReadFile

// readAssembly returns the Harmony facts of the DLL at path, from c or by reading it, and
// the file's SHA-256 sum when it read the file for the cache ("" without one): the missing
// game API check takes it from there instead of reading every DLL again (#34).
// Failures are not cached: they are cheap and rare, and read again with the same error.
//
// A DLL whose sum c knows from its listing (DLLSums) and whose facts it has is not opened.
func readAssembly(c AssemblyCache, m *Mod, asset content.Asset, skipped bool) (a *harmony.Assembly, sum string, cached bool, err error) {
	path := asset.Path
	if c == nil {
		a, err = readDLL(path, skipped)
		return a, "", false, err
	}
	sums, _ := c.(DLLSums)
	f, listed := dllFile(m, asset, time.Now())
	listed = listed && sums != nil
	if listed {
		if sum, ok := sums.Sum(f); ok {
			if a, ok := c.Get(AssemblyCacheKey(sum, skipped)); ok {
				return a, sum, true, nil
			}
		}
	}
	b, err := readDLLFile(path)
	if err != nil {
		a, err = readDLL(path, skipped) // the same error as without a cache
		return a, "", false, err
	}
	h := sha256.Sum256(b)
	sum = hex.EncodeToString(h[:])
	if listed && int64(len(b)) == f.Size {
		sums.PutSum(f, sum)
	}
	key := AssemblyCacheKey(sum, skipped)
	if a, ok := c.Get(key); ok {
		return a, sum, true, nil
	}
	a, err = readDLL(path, skipped)
	if err == nil {
		c.Put(key, a)
	}
	return a, sum, false, err
}

// AssemblyCacheKey names the facts of a DLL with SHA-256 sum read with the skip flag, for
// this analyzer and cache version.
func AssemblyCacheKey(sum string, skipped bool) string {
	flag := "h"
	if skipped {
		flag = "s"
	}
	return sum + "-" + flag + "-a" + strconv.Itoa(Version) + "c" + strconv.Itoa(AsmCacheVersion)
}
