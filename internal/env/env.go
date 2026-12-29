// Package env models RimWorld environments (game install + user data) and detects them (03 §3).
package env

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Environment is one game install plus one user data directory (03 §3.1).
type Environment struct {
	ID           string
	GameID       string `json:"-"` // Installation identity; omitted from existing interface output.
	Name         string
	GameRoot     string
	UserDataRoot string
	GameVersion  string // e.g. "1.6.4633 rev1261"
	Launch       string // "direct" or "steam"
	CreatedAt    time.Time
}

// Version retains the full game version; unknown numeric components are -1.
type Version struct {
	Full                     string
	Major, Minor, Build, Rev int
}

// ParseVersion accepts a major.minor version with an optional build and revision.
func ParseVersion(s string) Version {
	v := Version{Full: strings.TrimSpace(s), Major: -1, Minor: -1, Build: -1, Rev: -1}
	fields := strings.Fields(v.Full)
	if len(fields) == 0 {
		return v
	}
	parts := strings.Split(fields[0], ".")
	if len(parts) < 2 {
		return v
	}
	// major.minor stands on its own (MajorMinor has always read only those two);
	// build and revision count only in the exact "X.Y.B revR" form
	mj, err1 := strconv.Atoi(parts[0])
	mn, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || mj < 0 || mn < 0 {
		return v
	}
	v.Major, v.Minor = mj, mn
	if len(parts) > 3 || len(fields) > 2 {
		return v
	}
	nums := []int{-1, -1, -1, -1}
	if len(fields) == 2 {
		if len(parts) != 3 || !strings.HasPrefix(fields[1], "rev") {
			return v
		}
		parts = append(parts, strings.TrimPrefix(fields[1], "rev"))
	}
	for i, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return v
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return v
		}
		nums[i] = n
	}
	v.Build, v.Rev = nums[2], nums[3]
	return v
}

// Short returns the major.minor version, or "" if unknown.
func (v Version) Short() string {
	if v.Major < 0 || v.Minor < 0 {
		return ""
	}
	return strconv.Itoa(v.Major) + "." + strconv.Itoa(v.Minor)
}

func (v Version) HasBuild() bool { return v.Build >= 0 }

// SameBuild compares build and revision only when both builds are recorded.
func (v Version) SameBuild(o Version) (same bool, known bool) {
	if !v.HasBuild() || !o.HasBuild() {
		return false, false
	}
	return v.Build == o.Build && v.Rev == o.Rev, true
}

func (v Version) String() string { return v.Full }

// MajorMinor returns the "1.6" part of a RimWorld version string, or "" if unknown.
func MajorMinor(v string) string { return ParseVersion(v).Short() }

// ReadGameVersion reads the game's Version.txt (VersionFile).
func ReadGameVersion(gameRoot string) string {
	b, err := os.ReadFile(VersionFile(gameRoot))
	if err != nil {
		return ""
	}
	s := strings.TrimPrefix(string(b), string([]byte{0xEF, 0xBB, 0xBF}))
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// ManagedDir is the folder holding the game's own managed assemblies, or "" when none does
// (05 §5.3, §5.4): the first that contains Assembly-CSharp.dll of
// <game_root>/RimWorldWin64_Data/Managed, RimWorldLinux_Data/Managed,
// RimWorldMac.app/Contents/Resources/Data/Managed (1.6), the game folder itself (1.7) and
// RimWorld.app/Contents/MacOS (1.7 on macOS). When Version.txt says 1.7 or later the 1.7
// folders come first: a 1.6 install updated to 1.7 can keep the old Unity folder with its
// Assembly-CSharp.dll, and reading that one the game's own System.* libraries were never
// seen, so a Mod's old copy of one was taken for them (#61).
func ManagedDir(gameRoot string) string {
	unity := []string{filepath.Join(gameRoot, "RimWorldWin64_Data", "Managed"), filepath.Join(gameRoot, "RimWorldLinux_Data", "Managed"),
		filepath.Join(gameRoot, "RimWorldMac.app", "Contents", "Resources", "Data", "Managed")}
	waylith := []string{gameRoot, filepath.Join(gameRoot, "RimWorld.app", "Contents", "MacOS")}
	dirs := append(unity, waylith...)
	if WaylithVersion(ReadGameVersion(gameRoot)) {
		dirs = append(waylith, unity...)
	}
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(d, "Assembly-CSharp.dll")); err == nil {
			return d
		}
	}
	return ""
}

// WaylithVersion: version is 1.7 or later, the builds on the Waylith engine.
func WaylithVersion(version string) bool {
	mm := MajorMinor(version)
	return mm != "" && !VersionLess(mm, "1.7")
}

// executables are the game's programs: Windows 1.6 and 1.7, native Linux 1.6
// (RimWorldLinux) and 1.7 (RimWorld, an ELF file with no extension), macOS bundles.
var executables = []string{"RimWorldWin64.exe", "RimWorld.exe", "RimWorldWin.exe", "RimWorldLinux", "RimWorld", "RimWorldMac.app", "RimWorld.app"}

// hasProgram: dir holds the program name; a bundle (.app) is a folder, every other program a
// file (a folder named RimWorld is not 1.7's Linux program).
func hasProgram(dir, name string) bool {
	st, err := os.Stat(filepath.Join(dir, name))
	return err == nil && (st.IsDir() == strings.HasSuffix(name, ".app"))
}

// LinuxProgram is the native Linux game's program in gameRoot, "" when there is none: 1.7's
// RimWorld (Waylith) or 1.6's RimWorldLinux (Unity), the one Version.txt names first, since a
// 1.6 install updated to 1.7 can keep the old program.
func LinuxProgram(gameRoot string) string {
	names := []string{"RimWorldLinux", "RimWorld"}
	if WaylithVersion(ReadGameVersion(gameRoot)) {
		names = []string{"RimWorld", "RimWorldLinux"}
	}
	for _, n := range names {
		if hasProgram(gameRoot, n) {
			return filepath.Join(gameRoot, n)
		}
	}
	return ""
}

// HasProgram reports whether dir holds one of the game's programs.
func HasProgram(dir string) bool {
	for _, e := range executables {
		if hasProgram(dir, e) {
			return true
		}
	}
	return false
}

// LooksLikeGameRoot reports whether dir contains a RimWorld executable or Data/Core.
func LooksLikeGameRoot(dir string) bool {
	return (HasProgram(dir) || isDir(filepath.Join(DataDir(dir), "Core"))) && !IncompleteGameDownload(dir)
}

// IncompleteGameDownload distinguishes an interrupted RSC install from an
// ordinary game: files can arrive before the matching completion receipt.
func IncompleteGameDownload(dir string) bool {
	marker := filepath.Join(dir, ".rimarcho", "game-294100")
	if _, err := os.Lstat(marker); os.IsNotExist(err) {
		return false
	}
	identity := gameReceipt(marker)
	return identity == "" || identity != gameReceipt(marker+".ready")
}

func gameReceipt(path string) string {
	const limit = 64 << 10
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return ""
	}
	return string(data)
}

// ModsConfigPath is the user's ModsConfig.xml (read-only for RimArcho in M1).
func ModsConfigPath(userDataRoot string) string {
	return filepath.Join(userDataRoot, "Config", "ModsConfig.xml")
}

// PlayerLog locates Player.log per 03 §3.3: 1.7+ uses Logs/, older versions the root.
// For 1.7+ and an unknown version both are checked and the newest wins: a launch with
// its own user data folder writes <root>/Player.log (-logfile, 03 §6.3) in every version.
// Returns "" if none exists.
func PlayerLog(userDataRoot, gameVersion string) string {
	newer := filepath.Join(userDataRoot, "Logs", "Player.log")
	older := filepath.Join(userDataRoot, "Player.log")
	cands := []string{newer, older}
	if mm := MajorMinor(gameVersion); mm != "" && VersionLess(mm, "1.7") {
		cands = []string{older}
	}
	best, bestT := "", time.Time{}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && (best == "" || st.ModTime().After(bestT)) {
			best, bestT = c, st.ModTime()
		}
	}
	return best
}

// VersionLess compares dotted numeric versions ("1.10" > "1.9").
func VersionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if pa[i] != pb[i] {
			if len(pa[i]) != len(pb[i]) {
				return len(pa[i]) < len(pb[i])
			}
			return pa[i] < pb[i]
		}
	}
	return len(pa) < len(pb)
}

// AppHome is RimArcho's own data directory (17 §3). RIMARCHO_HOME overrides it, which the
// tests use to stay inside a temporary directory.
func AppHome() (string, error) {
	if h := os.Getenv("RIMARCHO_HOME"); h != "" {
		return h, nil
	}
	switch runtime.GOOS {
	case "windows":
		if a := os.Getenv("APPDATA"); a != "" {
			return filepath.Join(a, "RimArcho"), nil
		}
	case "darwin":
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, "Library", "Application Support", "RimArcho"), nil
		}
	}
	return xdgAppHome()
}

func xdgAppHome() (string, error) {
	if x := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "rimarcho"), nil
	}
	h, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(h) {
		return "", fmt.Errorf("cannot locate RimArcho data: set an absolute HOME or XDG_DATA_HOME, or set RIMARCHO_HOME")
	}
	return filepath.Join(h, ".local", "share", "rimarcho"), nil
}
