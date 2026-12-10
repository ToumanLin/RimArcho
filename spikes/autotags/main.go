// Spike (research, docs/research/2026-12-11_auto-mod-tags.md): read the Harmony layer of
// every DLL under a Mod's Assemblies folders, for Mods the store has no DLL facts for.
// Reads a JSON-lines file of {"pkg","path"} on stdin and writes {"pkg","types","harmony"}
// lines on stdout; read-only.
//
//	go run ./spikes/autotags < paths.jsonl > harmony.jsonl
package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/harmony"
)

type in struct{ Pkg, Path string }

type out struct {
	Pkg     string      `json:"pkg"`
	Types   []string    `json:"types"`
	Harmony [][2]string `json:"harmony"`
	DLLs    int         `json:"dlls"`
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	enc := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		var m in
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		o := out{Pkg: m.Pkg}
		seen := map[string]bool{}
		filepath.WalkDir(m.Path, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".dll") ||
				!strings.Contains(strings.ToLower(p), "assemblies") {
				return nil
			}
			base := strings.ToLower(filepath.Base(p))
			if seen[base] || harmony.SkippedFor(base, m.Pkg, harmony.DefaultSkip) {
				return nil
			}
			seen[base] = true
			r, err := harmony.Read(p, false)
			if err != nil {
				return nil
			}
			o.DLLs++
			if len(o.Types) < 3000 {
				o.Types = append(o.Types, r.Types...)
			}
			for _, pt := range r.Patches {
				o.Harmony = append(o.Harmony, [2]string{pt.TargetType, pt.TargetMethod})
			}
			return nil
		})
		enc.Encode(o)
	}
}
