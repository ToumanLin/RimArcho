package env

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/vdf"
)

// WorkshopAppID is RimWorld's Steam app ID.
const WorkshopAppID = "294100"

// DetectOptions makes detection testable; nil/zero values mean "use this machine".
type DetectOptions struct {
	SteamRoots   []string // candidate Steam client installs
	ManualRoots  []string // candidate non-Steam game installs
	Home         string
	GOOS         string
	SkipRegistry bool
}

// Detected is a suggestion only; nothing is written until the player confirms (03 §3.2).
type Detected struct {
	GameRoot     string
	UserDataRoot string
	WorkshopRoot string
	GameVersion  string
	Launch       string
	SteamLibrary string
	Tried        []string // locations that were checked, in order
}

// Detect runs the 03 §3.2 search order and suggests the best-ranked game folder (gameRank).
func Detect(o DetectOptions) Detected {
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.Home == "" {
		o.Home, _ = os.UserHomeDir()
	}
	if o.SteamRoots == nil {
		o.SteamRoots = defaultSteamRoots(o)
	}
	if o.ManualRoots == nil {
		o.ManualRoots = defaultManualRoots(o.GOOS, o.Home)
	}
	var d Detected
	best := -1
	// Every Steam library, then the usual folders; the best-ranked folder wins (gameRank),
	// the first one on a tie, so a Steam install wins over a copy of the same standing.
	for _, lib := range SteamLibraries(o.SteamRoots) {
		g := filepath.Join(lib, "steamapps", "common", "RimWorld")
		d.Tried = append(d.Tried, g)
		if r := gameRank(g, lib); r > best {
			best = r
			d.GameRoot, d.Launch, d.SteamLibrary, d.WorkshopRoot = g, "steam", lib, ""
			ws := filepath.Join(lib, "steamapps", "workshop", "content", WorkshopAppID)
			if isDir(ws) {
				d.WorkshopRoot = ws
			}
		}
	}
	for _, g := range o.ManualRoots {
		d.Tried = append(d.Tried, g)
		if r := gameRank(g, ""); r > best {
			best = r
			d.GameRoot, d.Launch, d.SteamLibrary, d.WorkshopRoot = g, "direct", "", ""
		}
	}
	if d.GameRoot != "" {
		d.GameVersion = ReadGameVersion(d.GameRoot)
	}
	for _, u := range gameUserDataCandidates(o, d.GameRoot) {
		d.Tried = append(d.Tried, u)
		if isDir(u) {
			d.UserDataRoot = u
			break
		}
	}
	return d
}

// DetectAll is Detect without stopping at the first hit: every RimWorld install in the
// Steam libraries and the usual folders, in the same order (the first-run guide lets the
// player pick several, 16 §2.15). Each carries the shared user data folder.
func DetectAll(o DetectOptions) []Detected {
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.Home == "" {
		o.Home, _ = os.UserHomeDir()
	}
	if o.SteamRoots == nil {
		o.SteamRoots = defaultSteamRoots(o)
	}
	if o.ManualRoots == nil {
		o.ManualRoots = defaultManualRoots(o.GOOS, o.Home)
	}
	var out []Detected
	seen := map[string]bool{}
	add := func(d Detected) {
		k := PathKey(d.GameRoot)
		if seen[k] {
			return
		}
		seen[k] = true
		d.GameVersion = ReadGameVersion(d.GameRoot)
		for _, u := range gameUserDataCandidates(o, d.GameRoot) {
			if isDir(u) {
				d.UserDataRoot = u
				break
			}
		}
		out = append(out, d)
	}
	for _, lib := range SteamLibraries(o.SteamRoots) {
		g := filepath.Join(lib, "steamapps", "common", "RimWorld")
		if !LooksLikeGameRoot(g) {
			continue
		}
		d := Detected{GameRoot: g, Launch: "steam", SteamLibrary: lib}
		if ws := filepath.Join(lib, "steamapps", "workshop", "content", WorkshopAppID); isDir(ws) {
			d.WorkshopRoot = ws
		}
		add(d)
	}
	for _, g := range o.ManualRoots {
		if LooksLikeGameRoot(g) {
			add(Detected{GameRoot: g, Launch: "direct"})
		}
	}
	// The best-ranked first (gameRank), each rank in search order: the first-run guide makes
	// the first one the current Game Config (16 §2.15).
	sort.SliceStable(out, func(i, j int) bool {
		return gameRank(out[i].GameRoot, out[i].SteamLibrary) > gameRank(out[j].GameRoot, out[j].SteamLibrary)
	})
	return out
}

// gameRank orders the folders detection finds (03 §3.2, #62): -1 for a folder that does not
// look like a game; otherwise 4 when it holds the game's program (CanStart), 2 more when it
// has Version.txt, and 1 more when it is in a Steam library that Steam says holds RimWorld
// (steamapps/appmanifest_294100.acf). A RimWorld folder with only Data/Core (a stray copy of
// the game's data, what an uninstall or a broken copy leaves) is found, but a folder that can
// start the game comes before it.
func gameRank(dir, library string) int {
	if !LooksLikeGameRoot(dir) {
		return -1
	}
	r := 0
	if CanStart(dir) {
		r += 4
	}
	if ReadGameVersion(dir) != "" {
		r += 2
	}
	if library != "" {
		if _, err := os.Stat(filepath.Join(library, "steamapps", "appmanifest_"+WorkshopAppID+".acf")); err == nil {
			r++
		}
	}
	return r
}

// CanStart reports whether dir holds one of the game's programs (RimWorldWin64.exe,
// RimWorld.exe, RimWorldLinux, RimWorld.app …), so a launch can start it. LooksLikeGameRoot
// also takes a folder with only Data/Core.
func CanStart(dir string) bool {
	for _, e := range executables {
		if _, err := os.Stat(filepath.Join(dir, e)); err == nil {
			return true
		}
	}
	return false
}

// SteamLibraries returns each Steam root plus every library listed in its libraryfolders.vdf,
// de-duplicated, in file order.
func SteamLibraries(steamRoots []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		if runtime.GOOS != "windows" {
			if real, err := filepath.EvalSymlinks(p); err == nil {
				p = real
			}
		}
		k := PathKey(p)
		if !seen[k] {
			seen[k] = true
			out = append(out, filepath.Clean(p))
		}
	}
	for _, root := range steamRoots {
		var b []byte
		for _, f := range []string{filepath.Join(root, "steamapps", "libraryfolders.vdf"), filepath.Join(root, "config", "libraryfolders.vdf")} {
			if bb, err := os.ReadFile(f); err == nil {
				b = bb
				break
			}
		}
		if b == nil {
			if isDir(filepath.Join(root, "steamapps")) {
				add(root)
			}
			continue
		}
		add(root)
		n, err := vdf.Parse(b)
		if err != nil {
			continue
		}
		lf := n.Get("libraryfolders")
		if lf == nil {
			continue
		}
		for _, c := range lf.Children {
			if c.Children == nil { // very old format: "1" "D:\\SteamLibrary"
				if c.Key != "" && c.Key[0] >= '0' && c.Key[0] <= '9' {
					add(c.Value)
				}
			} else {
				add(c.Str("path"))
			}
		}
	}
	return out
}

func defaultSteamRoots(o DetectOptions) []string {
	var roots []string
	if o.GOOS == "windows" && !o.SkipRegistry {
		if r := registrySteamPath(); r != "" {
			roots = append(roots, filepath.FromSlash(r))
		}
	}
	switch o.GOOS {
	case "windows":
		roots = append(roots, `C:\Program Files (x86)\Steam`, `C:\Program Files\Steam`)
	case "darwin":
		roots = append(roots, filepath.Join(o.Home, "Library", "Application Support", "Steam"))
	default:
		roots = append(roots, filepath.Join(o.Home, ".steam", "steam"), filepath.Join(o.Home, ".steam", "root"),
			filepath.Join(o.Home, ".local", "share", "Steam"),
			filepath.Join(o.Home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
			filepath.Join(o.Home, ".var", "app", "com.valvesoftware.Steam", "data", "Steam"),
			filepath.Join(o.Home, "snap", "steam", "common", ".local", "share", "Steam"))
	}
	return roots
}

// defaultManualRoots are the fixed candidate folders, then every RimWorld* folder in the
// games folders (GameParents: each fixed drive's Games and GOG Games on Windows), so
// `D:\Games\RimWorld 1.7` is found too (03 §3.2).
func defaultManualRoots(goos, home string) []string {
	var fixed []string
	switch goos {
	case "windows":
		fixed = []string{`C:\Games\RimWorld`, `D:\Games\RimWorld`, `C:\GOG Games\RimWorld`, `D:\GOG Games\RimWorld`, `C:\Program Files\RimWorld`, `C:\Program Files (x86)\RimWorld`}
	case "darwin":
		fixed = []string{"/Applications/RimWorld.app", "/Applications/RimWorld"}
	default:
		fixed = []string{filepath.Join(home, "GOG Games", "RimWorld"), filepath.Join(home, "Games", "RimWorld")}
	}
	seen := map[string]bool{}
	for _, f := range fixed {
		seen[PathKey(f)] = true
	}
	for _, g := range GameFoldersIn(GameParents(goos, home)) {
		if !seen[PathKey(g)] {
			seen[PathKey(g)] = true
			fixed = append(fixed, g)
		}
	}
	return fixed
}

// Searched says where detection looks (the guide's "looked in" line, 16 §2.15): how many
// Steam libraries, and the games folders that exist. With explicit ManualRoots (tests, the
// synthetic host) the folders are those roots' parents that exist.
func Searched(o DetectOptions) (libraries int, folders []string) {
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.Home == "" {
		o.Home, _ = os.UserHomeDir()
	}
	if o.SteamRoots == nil {
		o.SteamRoots = defaultSteamRoots(o)
	}
	libraries = len(SteamLibraries(o.SteamRoots))
	if o.ManualRoots == nil {
		return libraries, GameParents(o.GOOS, o.Home)
	}
	seen := map[string]bool{}
	for _, r := range o.ManualRoots {
		p := filepath.Dir(filepath.Clean(r))
		if k := PathKey(p); !seen[k] && isDir(p) {
			seen[k] = true
			folders = append(folders, p)
		}
	}
	return libraries, folders
}

func userDataCandidates(goos, home string) []string {
	switch goos {
	case "windows":
		return []string{filepath.Join(home, "AppData", "LocalLow", "Ludeon Studios", "RimWorld by Ludeon Studios")}
	case "darwin":
		return []string{filepath.Join(home, "Library", "Application Support", "RimWorld")}
	default:
		return []string{
			filepath.Join(home, ".config", "unity3d", "Ludeon Studios", "RimWorld by Ludeon Studios"),
			filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".config", "unity3d", "Ludeon Studios", "RimWorld by Ludeon Studios"),
		}
	}
}

// WorkshopRootFor returns the workshop content dir of the Steam library holding gameRoot
// (…/steamapps/common/RimWorld → …/steamapps/workshop/content/294100), or "".
func WorkshopRootFor(gameRoot string) string {
	common := filepath.Dir(filepath.Clean(gameRoot))
	steamapps := filepath.Dir(common)
	if !strings.EqualFold(filepath.Base(common), "common") || !strings.EqualFold(filepath.Base(steamapps), "steamapps") {
		return ""
	}
	return filepath.Join(steamapps, "workshop", "content", WorkshopAppID)
}

// GameWorkshopFor is the Workshop folder a SteamCMD download keeps inside the game folder
// (force_install_dir puts steamapps there). It is not the Steam client's Workshop folder.
func GameWorkshopFor(gameRoot string) string {
	return filepath.Join(filepath.Clean(gameRoot), "steamapps", "workshop", "content", WorkshopAppID)
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// DefaultUserDataRoot is where the game keeps user data when not told otherwise.
func DefaultUserDataRoot() string {
	h, _ := os.UserHomeDir()
	return userDataCandidates(runtime.GOOS, h)[0]
}

// SteamExe locates the Steam client executable ("" if not found).
// Use SteamCommand when launching: Flatpak also needs an argument prefix.
func SteamExe(o DetectOptions) string {
	exe, _ := SteamCommand(o)
	return exe
}

// SteamCommand locates Steam and any arguments needed before -applaunch (09 §2).
func SteamCommand(o DetectOptions) (string, []string) {
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.Home == "" {
		o.Home, _ = os.UserHomeDir()
	}
	roots := o.SteamRoots
	if roots == nil {
		roots = defaultSteamRoots(o)
	}
	if o.GOOS == "linux" {
		if p, err := exec.LookPath("steam"); err == nil {
			return p, nil
		}
	}
	if o.GOOS == "darwin" {
		// The Steam folder in Application Support holds no launcher (real Mac, 2026-12-08):
		// Steam.app's program takes -applaunch as steam.exe does (a launch through it is not
		// verified on a Mac yet).
		for _, app := range []string{"/Applications", filepath.Join(o.Home, "Applications")} {
			p := filepath.Join(app, "Steam.app", "Contents", "MacOS", "steam_osx")
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	for _, r := range roots {
		if o.GOOS == "linux" && flatpakSteamRoot(o.Home, r) {
			continue // Scripts inside the Flatpak install need its sandbox.
		}
		names := []string{"steam.exe", "steam.sh", "steam"}
		if o.GOOS == "linux" {
			names = []string{"steam.sh", "steam"}
		}
		for _, name := range names {
			p := filepath.Join(r, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	if o.GOOS == "linux" {
		for _, root := range roots {
			if isDir(root) && flatpakSteamRoot(o.Home, root) {
				if p, err := exec.LookPath("flatpak"); err == nil {
					return p, []string{"run", "com.valvesoftware.Steam"}
				}
			}
		}
	}
	return "", nil
}

// DefaultUserDataFor is the game's default user data folder under the detection options
// (tests point Home at a fixture).
func DefaultUserDataFor(o DetectOptions) string {
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.Home == "" {
		o.Home, _ = os.UserHomeDir()
	}
	return userDataCandidates(o.GOOS, o.Home)[0]
}

// SteamGameFolders lists the RimWorld folders the Steam libraries hold now
// (<library>/steamapps/common/RimWorld that looks like a game, 03 §3.2 item 4).
func SteamGameFolders(o DetectOptions) []string {
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.Home == "" {
		o.Home, _ = os.UserHomeDir()
	}
	if o.SteamRoots == nil {
		o.SteamRoots = defaultSteamRoots(o)
	}
	var out []string
	for _, lib := range SteamLibraries(o.SteamRoots) {
		if g := filepath.Join(lib, "steamapps", "common", "RimWorld"); LooksLikeGameRoot(g) {
			out = append(out, g)
		}
	}
	return out
}

// WorkshopFolders lists the RimWorld Workshop content folders found in the Steam libraries
// (03 §2 item 3): the one in the library that holds the game first.
func WorkshopFolders(o DetectOptions) []string {
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.Home == "" {
		o.Home, _ = os.UserHomeDir()
	}
	if o.SteamRoots == nil {
		o.SteamRoots = defaultSteamRoots(o)
	}
	var first, rest []string
	for _, lib := range SteamLibraries(o.SteamRoots) {
		ws := filepath.Join(lib, "steamapps", "workshop", "content", WorkshopAppID)
		if !isDir(ws) {
			continue
		}
		if LooksLikeGameRoot(filepath.Join(lib, "steamapps", "common", "RimWorld")) {
			first = append(first, ws)
		} else {
			rest = append(rest, ws)
		}
	}
	return append(first, rest...)
}
