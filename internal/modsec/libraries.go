package modsec

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"strings"
	"sync"
)

// libraries.json lists well-known library files by SHA-256 (05 §5.7 "Libraries"): copies of
// Harmony and similar that many Mods ship. A listed file is not rated. Matching is by content
// only, never by file or Mod name: a changed copy of a library is scanned like any DLL.
//
//go:embed libraries.json
var librariesJSON []byte

var libraries = sync.OnceValue(func() map[string]string {
	var l []struct {
		SHA256 string `json:"sha256"`
		Name   string `json:"name"`
	}
	json.Unmarshal(librariesJSON, &l)
	out := map[string]string{}
	for _, x := range l {
		out[strings.ToLower(x.SHA256)] = x.Name
	}
	return out
})

func knownLibrary(sha string) string { return libraries()[sha] }

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
