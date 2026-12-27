package modsec

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"strings"
	"sync"
)

// libraries.json lists well-known library files by SHA-256 (05 §5.7 "Libraries"). A listed
// file is not rated. Matching is by content only, never by file or Mod name: a changed copy
// is scanned like any DLL. It holds the DLLs RimWorld 1.7 ships and names in its
// RimWorld.deps.json (1.7.5041: the .NET runtime and the game's own): No Forced Slowdown
// carried 122 of them in its 1.5 folder and was said to download and run programs.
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
