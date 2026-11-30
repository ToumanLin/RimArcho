package workshoppublish

import (
	"path"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/content"
)

// layout knows which paths of a Mod the game can load. Every game version and every
// condition counts: the upload serves all of them. Paths are relative, slash-separated
// and lower case.
type layout struct {
	folders []string // LoadFolders.xml's; the Mod itself, Common/ and versions always count
	outside []string // LoadFolders.xml entries that are not inside the Mod, as written
}

func newLayout(loadFoldersXML string) layout {
	var l layout
	for _, f := range content.DeclaredFolders(loadFoldersXML) {
		clean := path.Clean(strings.Trim(strings.ReplaceAll(f, `\`, "/"), "/"))
		switch {
		case clean == ".":
		case clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, ":"):
			l.outside = append(l.outside, f)
		default:
			l.folders = append(l.folders, strings.ToLower(clean))
		}
	}
	return l
}

// contentDirs are the folders of a load folder the game (or the Lunar framework) reads;
// About is read for every Mod.
var contentDirs = []string{"about", "assemblies", "assetbundles", "defs", "languages", "lunar", "materials", "news", "patches", "sounds", "strings", "textures"}

// within lists rel as seen from each load folder that holds it.
func (l layout) within(rel string) []string {
	out := []string{rel}
	if first, rest, ok := strings.Cut(rel, "/"); ok && (first == "common" || content.IsVersionFolder(first)) {
		out = append(out, rest)
	}
	for _, f := range l.folders {
		if rest, ok := strings.CutPrefix(rel, f+"/"); ok {
			out = append(out, rest)
		}
	}
	return out
}

// loads reports whether the game can load something at or under rel: rel is in a content
// folder, or is (or holds) a folder LoadFolders.xml names.
func (l layout) loads(rel string) bool {
	for _, f := range l.folders {
		if f == rel || strings.HasPrefix(f, rel+"/") {
			return true
		}
	}
	return slices.ContainsFunc(l.within(rel), func(r string) bool {
		first, _, _ := strings.Cut(r, "/")
		return slices.Contains(contentDirs, first)
	})
}

// loadsDLL reports whether a DLL is where the game, or the Lunar framework, loads code from.
func (l layout) loadsDLL(rel string) bool {
	return slices.ContainsFunc(l.within(rel), func(r string) bool {
		return strings.HasPrefix(r, "assemblies/") || strings.HasPrefix(r, "lunar/components/")
	})
}

// developmentNames are version control, editor and system entries, left out anywhere.
var developmentNames = []string{".git", ".gitignore", ".gitattributes", ".gitmodules", ".github", ".svn", ".hg", ".vs", ".vscode", ".idea", ".editorconfig", ".ds_store"}

// skip says why an entry is left out by default, "" to upload it. Nothing the game can
// load is left out, except the well-known development names. project reports a C# project
// or solution beside the entry.
func (l layout) skip(rel string, dir bool, project func() bool) string {
	name := path.Base(rel)
	named := slices.ContainsFunc(l.folders, func(f string) bool { return f == rel || strings.HasPrefix(f, rel+"/") })
	switch {
	case slices.Contains(developmentNames, name) && !named:
		return "version control, editor or system file"
	case strings.HasPrefix(name, ".") && !l.loads(rel):
		return "hidden (its name starts with a dot)"
	case dir && (name == "bin" || name == "obj") && !l.loads(rel):
		parents := strings.Split(path.Dir(rel), "/")
		if slices.Contains(parents, "source") || slices.Contains(parents, "src") || project() {
			return "C# build output"
		}
	}
	return ""
}

// warning names what a Workshop page or its subscribers may not expect; nothing is refused
// for its type.
func (l layout) warning(rel string) string {
	name := path.Base(rel)
	if strings.HasPrefix(name, ".") {
		return "hidden file, kept because it is in a folder the game loads"
	}
	switch path.Ext(name) {
	case ".dll":
		if !l.loadsDLL(rel) {
			return "DLL outside every Assemblies folder the game loads"
		}
	case ".exe", ".com", ".scr", ".msi", ".bat", ".cmd", ".ps1", ".vbs", ".js", ".sh", ".lnk":
		return "program or script; Steam can remove an item for carrying a program"
	case ".zip", ".7z", ".rar", ".gz", ".tar", ".xz", ".bz2", ".sha256":
		return "archive or checksum, which the game does not load"
	case ".pfx", ".pem", ".key", ".snk":
		return "may hold a private key"
	}
	return ""
}
