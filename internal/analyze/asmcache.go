package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strconv"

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

// AsmCacheVersion is part of every key: it changes when harmony.Read's output changes
// without analyze.Version.
const AsmCacheVersion = 1

// readDLL reads a DLL's Harmony facts (tests count the reads).
var readDLL = harmony.Read

// readAssembly returns the Harmony facts of the DLL at path, from c or by reading it, and
// the file's SHA-256 sum when it read the file for the cache ("" without one): the missing
// game API check takes it from there instead of reading every DLL again (#34).
// Failures are not cached: they are cheap and rare, and read again with the same error.
func readAssembly(c AssemblyCache, path string, skipped bool) (a *harmony.Assembly, sum string, cached bool, err error) {
	if c == nil {
		a, err = readDLL(path, skipped)
		return a, "", false, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		a, err = readDLL(path, skipped) // the same error as without a cache
		return a, "", false, err
	}
	h := sha256.Sum256(b)
	sum = hex.EncodeToString(h[:])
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
