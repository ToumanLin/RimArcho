package env

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The macOS game is an application bundle inside the game folder, which otherwise looks
// like the other systems' (Data/, Mods/, Version.txt). Steam's Mac depot, seen on the real
// install (M4, macOS 26, 2026-12-08):
//   - 1.7 (Waylith): RimWorld.app; its program, RimWorld.dll, Waylith.dll and
//     Assembly-CSharp.dll sit in RimWorld.app/Contents/MacOS (Info.plist names the program
//     "RimWorld"). Steam's app info for 294100 names RimWorld.app as the default macOS
//     launch entry.
//   - 1.6 and earlier (Unity): RimWorldMac.app, Steam's "RimWorld (1.6 and earlier)" entry;
//     Unity keeps the managed assemblies in Contents/Resources/Data/Managed (not on this
//     Mac: Unity's Mac player layout).
//
// Since 1.7.5041 (2026-12-24) Data/ and Version.txt are inside RimWorld.app, and the game
// reads Mods/ there too: its GenFilePaths takes the folder around Application.dataPath,
// which is RimWorld.app/Contents on macOS. Until 1.7.5028 they were beside the bundle.

// MacBundles are the game's bundle names, 1.7 first.
var MacBundles = []string{"RimWorld.app", "RimWorldMac.app"}

// MacBundle is the game's application bundle in gameRoot ("" when none): RimWorld.app
// before RimWorldMac.app, unless the game's version is before 1.7.
func MacBundle(gameRoot, version string) string {
	names := MacBundles
	if mm := MajorMinor(version); mm != "" && VersionLess(mm, "1.7") {
		names = []string{MacBundles[1], MacBundles[0]}
	}
	for _, n := range names {
		p := filepath.Join(gameRoot, n)
		if isDir(filepath.Join(p, "Contents")) {
			return p
		}
	}
	return ""
}

// ContentDir is the folder that holds the game's Data/, Mods/ and Version.txt: the bundle
// inside gameRoot that has Data/Core or Version.txt, else gameRoot itself.
func ContentDir(gameRoot string) string {
	for _, n := range MacBundles {
		if b := filepath.Join(gameRoot, n); isDir(filepath.Join(b, "Data", "Core")) || fileIn(b, "Version.txt") {
			return b
		}
	}
	return gameRoot
}

// DataDir is the game's Data/ (Core and the DLC).
func DataDir(gameRoot string) string { return filepath.Join(ContentDir(gameRoot), "Data") }

// ModsDir is the game's own Mods/, which need not exist.
func ModsDir(gameRoot string) string { return filepath.Join(ContentDir(gameRoot), "Mods") }

// VersionFile is the game's Version.txt.
func VersionFile(gameRoot string) string { return filepath.Join(ContentDir(gameRoot), "Version.txt") }

// InGameLayout reports whether path is the folder name ("Data", "Mods") in one of the places
// a game at gameRoot can keep it: beside the bundles or inside one.
func InGameLayout(path, gameRoot, name string) bool {
	for _, dir := range append([]string{""}, MacBundles...) {
		if PathKey(path) == PathKey(filepath.Join(gameRoot, dir, name)) {
			return true
		}
	}
	return false
}

var plistExecutable = regexp.MustCompile(`<key>\s*CFBundleExecutable\s*</key>\s*<string>([^<]+)</string>`)

// BundleExecutable is the program macOS starts for bundle: Contents/MacOS/<CFBundleExecutable>
// from Contents/Info.plist, or the bundle's name without .app when the plist cannot be read
// (a binary plist, say). "" when that file does not exist.
func BundleExecutable(bundle string) string {
	name := strings.TrimSuffix(filepath.Base(bundle), filepath.Ext(bundle))
	if b, err := os.ReadFile(filepath.Join(bundle, "Contents", "Info.plist")); err == nil && !bytes.HasPrefix(b, []byte("bplist")) {
		if m := plistExecutable.FindSubmatch(b); m != nil {
			if n := strings.TrimSpace(string(m[1])); n != "" && !strings.ContainsAny(n, `/\`) {
				name = n
			}
		}
	}
	p := filepath.Join(bundle, "Contents", "MacOS", name)
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return ""
	}
	return p
}

// ProgramDir is the folder holding the game's own program files (Waylith.dll, RimWorld.dll
// in 1.7): the game folder, or a 1.7 Mac bundle's Contents/MacOS.
func ProgramDir(gameRoot string) string {
	bundle := filepath.Join(gameRoot, MacBundles[0])
	if _, err := os.Stat(bundle); err != nil {
		return gameRoot // every Windows and Linux game: one look instead of two
	}
	if d := filepath.Join(bundle, "Contents", "MacOS"); fileIn(d, "RimWorld.dll") || fileIn(d, "Waylith.dll") {
		return d
	}
	return gameRoot
}

func fileIn(dir, name string) bool {
	st, err := os.Stat(filepath.Join(dir, name))
	return err == nil && !st.IsDir()
}

// BundleGameRoot is the game folder holding the bundle that path lies in
// (<root>/RimWorld.app/Contents/MacOS/RimWorld.dll → <root>), or path unchanged when it
// is not inside one of the game's bundles. A log names files inside the bundle; the
// environment knows the folder around it.
func BundleGameRoot(path string) string {
	p := filepath.Clean(path)
	for d := p; ; {
		parent := filepath.Dir(d)
		if parent == d {
			return path
		}
		for _, b := range MacBundles {
			if strings.EqualFold(filepath.Base(d), b) {
				return parent
			}
		}
		d = parent
	}
}
