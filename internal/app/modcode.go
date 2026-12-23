package app

import (
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/dotnet"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// modCode is the DLLs the game may load from m for this game version, whatever the list
// enables beside it: folders another Mod switches on or off count both ways.
func modCode(ix *Index, m *store.Mod) []string {
	dir, lf, mm := ix.ModDir(m), m.Decl().LoadFolders, env.MajorMinor(ix.Env.GameVersion)
	var out []string
	seen := map[string]bool{}
	for _, all := range []bool{true, false} {
		for _, f := range content.CodeFiles(dir, content.Resolve(dir, lf, mm, func(string) bool { return all }).Folders) {
			if !seen[f.Path] {
				seen[f.Path] = true
				out = append(out, f.Path)
			}
		}
		if !strings.Contains(strings.ToLower(lf), "ifmod") {
			break
		}
	}
	return out
}

// codeStamp names the build of a Mod's DLLs (modCode).
func codeStamp(files []string) string {
	ids := make([]string, 0, len(files))
	for _, p := range files {
		if id, err := cachedMVID(p); err == nil && id != "" {
			ids = append(ids, id)
		}
	}
	return strings.Join(ids, " ")
}

// oldCode: none of the files is the build with module version ID code. A file that cannot be
// read may be it, so it counts as current, as does a Mod without files.
func oldCode(files []string, code string) bool {
	for _, p := range files {
		if id, err := cachedMVID(p); err != nil || strings.EqualFold(id, code) {
			return false
		}
	}
	return len(files) > 0
}

type mvidAt struct {
	size int64
	mod  time.Time
	id   string
}

var mvids sync.Map // path → mvidAt

// cachedMVID is dotnet.MVID, read again only when the file changed; "" for a DLL that is no
// .NET assembly.
func cachedMVID(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if v, ok := mvids.Load(path); ok {
		if c := v.(mvidAt); c.size == fi.Size() && c.mod.Equal(fi.ModTime()) {
			return c.id, nil
		}
	}
	id, err := dotnet.MVID(path)
	if err != nil && !dotnet.NoMVID(err) {
		return "", err
	}
	mvids.Store(path, mvidAt{fi.Size(), fi.ModTime(), id})
	return id, nil
}
