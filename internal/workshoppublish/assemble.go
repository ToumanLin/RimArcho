// Package workshoppublish assembles Workshop uploads: the maintainer's Archo Monitor item
// (17 §5.1) and players' own Mods (13 §4.4). Each has its own content rules.
package workshoppublish

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/scan"
)

var stableVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// ValidateVersion permits stable release names only, including in dry runs.
func ValidateVersion(version string) error {
	if !stableVersion.MatchString(version) {
		return errors.New("Workshop version must look like X.Y.Z; prereleases stay on GitHub only (use --version for a development build)")
	}
	return nil
}

// RetiredItem is the RimArcho program item Steam removed (17 §5.1): never published to again.
const RetiredItem uint64 = 3835688284

// ErrRetiredItem: the ID files still name the retired item. The maintainer passes --item with
// the Archo Monitor item, or --new-item to create it once (17 §5.1, bootstrap).
var ErrRetiredItem = errors.New("monitor/About/PublishedFileId.txt names the retired RimArcho item 3835688284; pass --item <Archo Monitor item ID>, or --new-item to create the Archo Monitor item")

// Title is the item's title in every language.
const Title = "Archo Monitor"

// Description and DescriptionZh are the item's English and Simplified Chinese
// descriptions in the repository, Steam BBCode; publish uses them without --description
// and --description-zh and adds the version line (17 §5.1).
const (
	Description   = "UserGuide/monitor-item.steam.txt"
	DescriptionZh = "UserGuide/monitor-item.zh-CN.steam.txt"
)

// PreviewAsset is the Workshop page's preview (an animated GIF) in the repository.
const PreviewAsset = "docs/assets/release-post/workshop-preview.gif"

// Item describes the assembled folder and the source file that remembers its ID.
// Tags are the item's Workshop tags: Mod and the game versions Monitor supports, the
// tags RimWorld's own uploader sets.
type Item struct {
	Folder, Preview, Monitor, IDFile string
	// Built is when the Monitor folder last changed (its newest file): Assemble takes the
	// newest of the release folder and monitor/build.ps1's output.
	Built time.Time
	ID    uint64
	Tags  []string
}

// Options: ID publishes to that item; New ignores the ID files and creates an item.
type Options struct {
	ID  uint64
	New bool
}

var gameVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

// Tags reads a Mod folder's About.xml: Mod, then each supported game version.
func Tags(folder string) ([]string, error) {
	return tagsOf(scan.ReadDecl(folder, false), "Archo Monitor")
}

func tagsOf(d scan.Decl, what string) ([]string, error) {
	if d.ParseError != "" {
		return nil, fmt.Errorf("%s About.xml: %s", what, d.ParseError)
	}
	tags := []string{"Mod"}
	for _, v := range d.SupportedVersions {
		if !gameVersion.MatchString(v) {
			return nil, fmt.Errorf("%s About.xml: supported version %q is not a game version like 1.6", what, v)
		}
		if !slices.Contains(tags, v) {
			tags = append(tags, v)
		}
	}
	if len(tags) == 1 {
		return nil, fmt.Errorf("%s About.xml lists no supported game versions", what)
	}
	return tags, nil
}

// Assemble copies a built Archo Monitor, and nothing else, into a fresh folder under dist/
// (17 §5.1 Upload): the item is a Mod, never a program. Each run uses a fresh folder, so a
// previous release cannot leave extra files. About.xml stays Monitor's.
func Assemble(root, version string, o Options) (*Item, error) {
	if err := ValidateVersion(version); err != nil {
		return nil, err
	}
	if o.ID == RetiredItem {
		return nil, errors.New("3835688284 is the retired RimArcho item; publish to the Archo Monitor item")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	// The build to publish: the newest Monitor version, then one that carries the weekly
	// data (Corpus/), then the newest files. A release folder of the version being published
	// can be older than monitor/build.ps1's output (an urgent publish of new weekly data
	// keeps the current release's version), and taking it would leave the new data out; and
	// a release folder unpacked from CI's zip carries UTC times that look newer than a
	// build made since in a zone west of UTC (release 1.2.0: the release folder without
	// Corpus/ was taken over build.ps1 -Corpus's output).
	var monitor, monVer string
	var monData bool
	var built time.Time
	for _, p := range []string{
		filepath.Join(root, "dist", "archo-"+version+"-windows-amd64", "monitor", "ArchoMonitor"),
		filepath.Join(root, "monitor", "ArchoMonitor"),
		filepath.Join(root, "monitor", "out", "ArchoMonitor"),
	} {
		if _, err := os.Stat(filepath.Join(p, "About", "About.xml")); err != nil {
			continue
		}
		t, v, data := newestFile(p), monitorVersion(p), hasCorpus(p)
		better := monitor == ""
		if !better {
			switch c := compareVersions(v, monVer); {
			case c != 0:
				better = c > 0
			case data != monData:
				better = data
			default:
				better = t.After(built)
			}
		}
		if better {
			monitor, built, monVer, monData = p, t, v, data
		}
	}
	if monitor == "" {
		return nil, errors.New("no built Archo Monitor found; run scripts/release.ps1 or monitor/build.ps1 first")
	}
	for _, p := range []string{"About/About.xml", "LoadFolders.xml", "1.5/Assemblies/ArchoMonitor.dll", "1.6/Assemblies/ArchoMonitor.dll", "1.7/Assemblies/ArchoMonitor.dll"} {
		if _, err := regular(filepath.Join(monitor, filepath.FromSlash(p))); err != nil {
			return nil, err
		}
	}
	if fi, err := os.Stat(filepath.Join(monitor, "Strings")); err != nil || !fi.IsDir() {
		return nil, errors.New("built Archo Monitor has no Strings directory")
	}
	// A Languages folder in a Mod that loads before Core takes the language's name and
	// translator credits from the game (GitHub #83): Monitor's texts live in Strings.
	if _, err := os.Stat(filepath.Join(monitor, "Languages")); err == nil {
		return nil, errors.New("built Archo Monitor has a Languages directory; its texts belong in Strings (GitHub #83)")
	}
	tags, err := Tags(monitor)
	if err != nil {
		return nil, err
	}
	preview := filepath.Join(monitor, "About", "Preview.png")
	if fi, err := regular(preview); errors.Is(err, os.ErrNotExist) {
		preview = ""
	} else if err != nil {
		return nil, err
	} else if fi.Size() >= 1<<20 {
		return nil, errors.New("Workshop preview must be smaller than 1 MB")
	}
	// The repository's Workshop preview, when present, replaces Monitor's Preview.png on
	// the item page. It stays outside the item folder: the game shows Preview.png.
	asset := filepath.Join(root, filepath.FromSlash(PreviewAsset))
	if fi, err := regular(asset); errors.Is(err, os.ErrNotExist) {
		asset = ""
	} else if err != nil {
		return nil, err
	} else if fi.Size() >= 1<<20 {
		return nil, fmt.Errorf("%s must be smaller than 1 MB", PreviewAsset)
	}
	idFile := filepath.Join(root, "monitor", "About", "PublishedFileId.txt")
	id := o.ID
	if !o.New {
		for _, f := range []string{idFile, filepath.Join(monitor, "About", "PublishedFileId.txt")} {
			if id != 0 {
				break
			}
			if id, err = ReadID(f); err != nil {
				return nil, err
			}
		}
		if id == RetiredItem {
			return nil, ErrRetiredItem
		}
	}
	// Unique staging folders avoid deleting an earlier dry run or following its links.
	if err := os.MkdirAll(filepath.Join(root, "dist"), 0o755); err != nil {
		return nil, err
	}
	folder, err := os.MkdirTemp(filepath.Join(root, "dist"), "workshop-"+version+"-")
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(folder)
		}
	}()
	if err := copyTree(monitor, folder); err != nil {
		return nil, err
	}
	// The staged ID file is always the item being published, never a copied old one.
	staged := filepath.Join(folder, "About", "PublishedFileId.txt")
	if err := os.Remove(staged); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if id != 0 {
		if err := WriteID(staged, id); err != nil {
			return nil, err
		}
	}
	if err := CheckContent(folder); err != nil {
		return nil, err
	}
	if asset != "" {
		preview = asset
	} else if preview != "" {
		preview = filepath.Join(folder, "About", "Preview.png")
	}
	ok = true
	return &Item{Folder: folder, Preview: preview, Monitor: monitor, Built: built, IDFile: idFile, ID: id, Tags: tags}, nil
}

// CheckContent refuses a folder that holds anything but a Mod: a program (.exe), an archive
// or checksum (.zip, .sha256, .tar.gz, .gz), or a .dll outside a game version's Assemblies
// folder. Steam removed item 3835688284 for carrying a program (17 §5.1). The one compressed
// file it takes is Monitor's weekly data, Corpus/<name>.json.gz, and only when it unpacks to
// JSON (corpusData).
func CheckContent(folder string) error {
	var bad []string
	err := filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		name := strings.ToLower(d.Name())
		switch {
		case strings.HasSuffix(name, ".gz") && corpusData(rel, path):
		case strings.HasSuffix(name, ".exe"), strings.HasSuffix(name, ".zip"), strings.HasSuffix(name, ".sha256"), strings.HasSuffix(name, ".gz"):
			bad = append(bad, rel)
		case strings.HasSuffix(name, ".dll"):
			if parts := strings.Split(rel, "/"); len(parts) != 3 || !gameVersion.MatchString(parts[0]) || parts[1] != "Assemblies" {
				bad = append(bad, rel)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return fmt.Errorf("the Workshop item may hold only the Archo Monitor Mod, but the staging folder has %s", strings.Join(bad, ", "))
	}
	return nil
}

// newestFile is the latest modification time of a file under dir.
func newestFile(dir string) time.Time {
	var t time.Time
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil && fi.ModTime().After(t) {
			t = fi.ModTime()
		}
		return nil
	})
	return t
}

// maxCorpusData bounds what corpusData unpacks: the weekly data is a few MB.
const maxCorpusData = 64 << 20

// corpusData reports a Monitor data file: directly in Corpus/, named *.json.gz, a single gzip
// stream that unpacks to at most maxCorpusData bytes of valid JSON. Anything else with .gz is
// an archive and stays refused.
func corpusData(rel, path string) bool {
	parts := strings.Split(rel, "/")
	if len(parts) != 2 || parts[0] != "Corpus" || !strings.HasSuffix(parts[1], ".json.gz") {
		return false
	}
	raw, err := readSmall(path, maxCorpusData)
	if err != nil {
		return false
	}
	br := bytes.NewReader(raw) // a ByteReader: gzip reads no further than its stream
	zr, err := gzip.NewReader(br)
	if err != nil {
		return false
	}
	zr.Multistream(false)
	b, err := io.ReadAll(io.LimitReader(zr, maxCorpusData+1))
	// nothing may follow the one gzip stream
	return err == nil && len(b) <= maxCorpusData && json.Valid(b) && br.Len() == 0
}

// ReadID treats an absent or empty file as a new item, and rejects malformed IDs.
func ReadID(path string) (uint64, error) {
	b, err := readSmall(path, 128)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	s := strings.TrimSpace(strings.TrimPrefix(string(b), string(rune(0xFEFF))))
	if s == "" {
		return 0, nil
	}
	id, err := ParseID(s)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	return id, nil
}

func ParseID(s string) (uint64, error) {
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("Workshop item ID must be a positive decimal integer")
		}
	}
	id, err := strconv.ParseUint(s, 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("Workshop item ID must be a positive decimal integer")
	}
	return id, nil
}

func WriteID(path string, id uint64) error {
	return os.WriteFile(path, []byte(strconv.FormatUint(id, 10)+"\n"), 0o644)
}

func regular(path string) (fs.FileInfo, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return fi, nil
}

func readSmall(path string, limit int64) ([]byte, error) {
	fi, err := regular(path)
	if err != nil {
		return nil, err
	}
	if fi.Size() > limit {
		return nil, fmt.Errorf("%s exceeds %d bytes", path, limit)
	}
	return os.ReadFile(path)
}

func copyRegular(src, dst string) error {
	if _, err := regular(src); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// copyTree copies regular files and refuses links.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a link; publish only regular Mod files", path)
		}
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		return copyRegular(path, to)
	})
}

// modVersionRe is About.xml's <modVersion>.
var modVersionRe = regexp.MustCompile(`<modVersion[^>]*>\s*([^<\s]+)\s*</modVersion>`)

// monitorVersion is a built Monitor's version from its About.xml ("" when it names none).
func monitorVersion(dir string) string {
	b, err := readSmall(filepath.Join(dir, "About", "About.xml"), 1<<20)
	if err != nil {
		return ""
	}
	if m := modVersionRe.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

// hasCorpus: a built Monitor carries the weekly data (monitor/build.ps1 -Corpus).
func hasCorpus(dir string) bool {
	for _, name := range []string{"corpus.json.gz", "translationmap.json.gz"} {
		fi, err := os.Lstat(filepath.Join(dir, "Corpus", name))
		if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
			return false
		}
	}
	return true
}

// CheckWeeklyData guards a real publication, not the standalone preview of a Mod.
func CheckWeeklyData(dir string) error {
	if !hasCorpus(dir) {
		return errors.New("Archo Monitor needs both corpus.json.gz and translationmap.json.gz; rebuild with monitor/build.ps1 -Corpus before publishing")
	}
	return nil
}

// compareVersions compares dotted versions number by number (1.10 > 1.9); a part that is
// not a number compares as text, and "" is the lowest.
func compareVersions(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" || b == "" {
		if a == "" {
			return -1
		}
		return 1
	}
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := "0", "0"
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		nx, ex := strconv.Atoi(x)
		ny, ey := strconv.Atoi(y)
		switch {
		case ex == nil && ey == nil && nx != ny:
			if nx < ny {
				return -1
			}
			return 1
		case (ex != nil || ey != nil) && x != y:
			return strings.Compare(x, y)
		}
	}
	return 0
}
