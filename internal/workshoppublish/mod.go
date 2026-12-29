package workshoppublish

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

const (
	// TitleMax is Steam's title limit in bytes (k_cchPublishedDocumentTitleMax, less its NUL).
	TitleMax = 128
	// PreviewMax: a preview image must be smaller than this.
	PreviewMax = 1 << 20
	// idRel is the one file the upload replaces: it always names the target item.
	idRel = "About/PublishedFileId.txt"
)

// ModFile is one uploaded file; Path is relative and slash-separated.
type ModFile struct {
	Path   string
	Size   int64
	SHA256 string
}

// LeftOut is a file or folder that is not uploaded, and why.
type LeftOut struct{ Path, Why string }

// ModItem is a player's own Mod as it is uploaded (13 §4.4).
type ModItem struct {
	Source string // the real folder: links on the way to it are resolved, links inside refused
	// IDFile is About/PublishedFileId.txt in Source, FileID what it names (0: nothing).
	IDFile string
	FileID uint64
	ID     uint64 // the target item, 0 to create one
	Title  string
	// Description is About.xml's, trimmed.
	Description string
	Tags        []string
	Files       []ModFile // in path order; holds the ID file when ID is known
	Bytes       int64
	LeftOut     []LeftOut
	Warnings    []string
	Preview     *ModFile // About/Preview.png, when there is one
}

// ModOptions: ID publishes to that item; New creates one; Known returns the item an
// unfinished first publish of the (real) folder created, for when the ID file names none;
// Exclude lists more relative paths (a file or a folder) to leave out.
type ModOptions struct {
	ID      uint64
	New     bool
	Known   func(source string) uint64
	Exclude []string
}

// ReadMod works out a Mod's upload and hashes every file. With stage (a new folder) it
// also copies them there, and each hash is of the bytes written to the copy. Title and
// tags follow RimWorld's own uploader. A link is refused, never followed (13 §4.4).
func ReadMod(folder, stage string, o ModOptions) (*ModItem, error) {
	real, err := source.RealPath(folder)
	if err != nil {
		return nil, err
	}
	// Reads go through root, which refuses any path that leaves the folder, also one
	// changed into a link while this runs.
	root, err := os.OpenRoot(real)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err := declarations(root, real); err != nil {
		return nil, err
	}
	exclude, err := normalizeExcludes(o.Exclude)
	if err != nil {
		return nil, err
	}
	d := scan.ReadDecl(real, false)
	m := &ModItem{Source: real, IDFile: filepath.Join(real, filepath.FromSlash(idRel))}
	if err := m.declare(d); err != nil {
		return nil, err
	}
	if err := m.target(o); err != nil {
		return nil, err
	}
	w := &modWalk{m: m, root: root, stage: stage, layout: newLayout(d.LoadFolders), exclude: exclude, matched: map[string]bool{}}
	for _, f := range w.layout.outside {
		m.warn("LoadFolders.xml names a folder outside the Mod, which is not uploaded: %q", f)
	}
	if err := filepath.WalkDir(real, w.visit); err != nil {
		return nil, err
	}
	for _, e := range exclude {
		if !w.matched[e] {
			m.warn("the excluded path %s is not in the Mod", e)
		}
	}
	m.Warnings = append(m.Warnings, w.private.warnings()...)
	return m, m.addID(stage)
}

// declarations refuses links among the files read before the walk refuses every link.
func declarations(root *os.Root, real string) error {
	if fi, err := root.Lstat("About/About.xml"); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a Mod folder: no regular file About/About.xml", real)
	}
	for _, p := range []string{"About", "LoadFolders.xml", idRel} {
		fi, err := root.Lstat(p)
		if err == nil && !fi.IsDir() && !fi.Mode().IsRegular() || p == "About" && (err != nil || !fi.IsDir()) {
			return linkError(p)
		}
	}
	return nil
}

func linkError(rel string) error {
	return fmt.Errorf("%s is a link, not a regular file or folder; links are never followed: use a real copy, or --exclude it", rel)
}

// declare takes the title, tags and description from About.xml.
func (m *ModItem) declare(d scan.Decl) error {
	if d.ParseError == "" && d.Name == "" {
		return errors.New("the Mod's About.xml has no <name>; the Workshop title comes from it")
	}
	tags, err := tagsOf(d, "the Mod's")
	switch {
	case err != nil:
		return err
	case strings.HasPrefix(d.PackageID, "ludeon."):
		return fmt.Errorf("%s is Ludeon's: the game and its DLC cannot be published", d.PackageID)
	case len(d.Name) > TitleMax:
		return fmt.Errorf("the Mod's name is %d bytes; a Workshop title has at most %d", len(d.Name), TitleMax)
	case !utf8.ValidString(d.Name) || strings.ContainsFunc(d.Name, unicode.IsControl):
		return errors.New("the Mod's name in About.xml has a line break or an invalid character")
	}
	m.Title, m.Tags, m.Description = d.Name, tags, scan.AboutDescription(m.Source)
	return nil
}

// target decides the item: an explicit ID, else the Mod's ID file, else the item an
// unfinished first publish created. New is refused when one is known.
func (m *ModItem) target(o ModOptions) error {
	var err error
	if m.FileID, err = ReadID(m.IDFile); err != nil {
		return err
	}
	var known uint64
	if o.Known != nil {
		known = o.Known(m.Source)
	}
	switch {
	case o.New && o.ID != 0:
		return errors.New("an item ID and --new-item cannot be used together")
	case o.New && m.FileID != 0:
		return fmt.Errorf("the Mod already has a Workshop item (%s names %d), so --new-item is refused; publish without it to update the item", idRel, m.FileID)
	case o.New && known != 0:
		return fmt.Errorf("an earlier publish of this folder already created item %d, so --new-item is refused; publish without it to update the item", known)
	case o.New:
		return nil
	case o.ID != 0:
		m.ID = o.ID
	case m.FileID != 0:
		m.ID = m.FileID
	default:
		m.ID = known
	}
	if m.ID == 0 {
		return fmt.Errorf("the Mod has no item ID (%s): add --new-item for its first publish, or --item <id> to update an item you own", idRel)
	}
	if m.ID == RetiredItem {
		return errors.New("3835688284 is the retired RimArcho item; it cannot be published to")
	}
	if m.FileID != 0 && m.FileID != m.ID {
		m.warn("%s names item %d, but this updates item %d; the file in the Mod folder stays as it is", idRel, m.FileID, m.ID)
	}
	return nil
}

func (m *ModItem) warn(format string, args ...any) {
	m.Warnings = append(m.Warnings, fmt.Sprintf(format, args...))
}

func normalizeExcludes(paths []string) ([]string, error) {
	exclude := make([]string, 0, len(paths))
	for _, e := range paths {
		// a backslash separates on every system: a Mod's paths are the same on Steam
		// everywhere, and Windows authors type them so (Linux would keep `Notes\todo.txt`
		// as one name)
		c := strings.Trim(path.Clean(strings.ReplaceAll(e, `\`, "/")), "/")
		if c == "" || c == "." || !filepath.IsLocal(filepath.FromSlash(c)) || filepath.IsAbs(e) {
			return nil, fmt.Errorf("--exclude %q must be a path inside the Mod folder", e)
		}
		c = strings.ToLower(c)
		if c == "about" || c == "about/about.xml" || c == strings.ToLower(idRel) {
			return nil, fmt.Errorf("--exclude %q: an item needs its About folder, About.xml and item ID", e)
		}
		exclude = append(exclude, c)
	}
	return exclude, nil
}

// modWalk reads a Mod's files in path order into m, copying them to stage when it is set.
type modWalk struct {
	m       *ModItem
	root    *os.Root
	stage   string
	layout  layout
	exclude []string
	matched map[string]bool
	private privateFound
}

func (w *modWalk) visit(p string, e fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(w.m.Source, p)
	if err != nil || rel == "." {
		return err
	}
	rel = filepath.ToSlash(rel)
	lower := strings.ToLower(rel)
	why := ""
	if slices.Contains(w.exclude, lower) {
		w.matched[lower] = true
		why = "excluded"
	} else {
		why = w.layout.skip(lower, e.IsDir(), func() bool { return hasProject(filepath.Dir(p)) })
	}
	if why != "" {
		w.m.LeftOut = append(w.m.LeftOut, LeftOut{Path: rel, Why: why})
		if e.IsDir() {
			return filepath.SkipDir
		}
		return nil
	}
	if e.IsDir() {
		return nil
	}
	// Windows junctions are ModeIrregular, symbolic links ModeSymlink: neither is a folder.
	if !e.Type().IsRegular() {
		return linkError(rel)
	}
	if lower == strings.ToLower(idRel) {
		return nil // addID puts in the target item's
	}
	f, err := w.read(rel)
	if err != nil {
		return err
	}
	w.m.add(f)
	if lower == "about/preview.png" {
		w.m.Preview = &f
	}
	if why := w.layout.warning(lower); why != "" {
		w.m.warn("%s: %s", rel, why)
	}
	return nil
}

// hasProject reports whether a folder holds a C# project or solution, so a bin or obj
// folder beside it is build output.
func hasProject(dir string) bool {
	entries, _ := os.ReadDir(dir)
	return slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".csproj", ".vbproj", ".fsproj", ".sln", ".slnx":
			return !e.IsDir()
		}
		return false
	})
}

func (m *ModItem) add(f ModFile) {
	m.Files = append(m.Files, f)
	m.Bytes += f.Size
}

// read hashes one file, and copies it into the staging folder.
func (w *modWalk) read(rel string) (ModFile, error) {
	// The file must be the one named here, not the target of a link put there since: root
	// follows links that stay inside the Mod.
	before, err := w.root.Lstat(rel)
	if err != nil {
		return ModFile{}, err
	}
	in, err := w.root.Open(rel)
	if err != nil {
		return ModFile{}, err
	}
	defer in.Close()
	if fi, err := in.Stat(); err != nil {
		return ModFile{}, err
	} else if !before.Mode().IsRegular() || !os.SameFile(before, fi) {
		return ModFile{}, linkError(rel)
	}
	h := sha256.New()
	read := io.Writer(h)
	if searchable(rel) {
		s := &privateSearch{}
		read = io.MultiWriter(h, s)
		defer func() { w.private.add(rel, s) }()
	}
	if w.stage == "" {
		n, err := io.Copy(read, in)
		return ModFile{Path: rel, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, err
	}
	to := filepath.Join(w.stage, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return ModFile{}, err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return ModFile{}, err
	}
	n, err := io.Copy(io.MultiWriter(out, read), in)
	return ModFile{Path: rel, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, errors.Join(err, out.Close())
}

// addID puts the target item's ID file in the upload. For a new item the worker writes it
// after Steam gives the ID.
func (m *ModItem) addID(stage string) error {
	if m.ID != 0 {
		text := strconv.FormatUint(m.ID, 10) + "\n"
		sum := sha256.Sum256([]byte(text))
		m.add(ModFile{Path: idRel, Size: int64(len(text)), SHA256: hex.EncodeToString(sum[:])})
		if stage != "" {
			if err := WriteID(filepath.Join(stage, filepath.FromSlash(idRel)), m.ID); err != nil {
				return err
			}
		}
	}
	slices.SortFunc(m.Files, func(a, b ModFile) int { return strings.Compare(a.Path, b.Path) })
	return nil
}
