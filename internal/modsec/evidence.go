package modsec

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var evidencePath = regexp.MustCompile("^[A-Za-z0-9_. /-]{1,160}$")

// OpenEvidence opens a slash-separated scan path below the Mod's physical directory.
// The caller owns the handle and must check the bytes against the preview before upload.
func OpenEvidence(dir, rel string) (*os.File, error) {
	if !filepath.IsAbs(dir) || !evidencePath.MatchString(rel) || !fs.ValidPath(rel) || !filepath.IsLocal(rel) {
		return nil, fs.ErrInvalid
	}
	// Pin each directory, including the physical Mod path. A renamed parent or
	// junction swapped in after the scan must not redirect the next open.
	dir = filepath.Clean(dir)
	volume := filepath.VolumeName(dir) + string(filepath.Separator)
	root, err := os.OpenRoot(volume)
	if err != nil {
		return nil, err
	}
	defer func() { root.Close() }()
	for part := range strings.SplitSeq(rel, "/") {
		if strings.TrimRight(part, ". ") != part {
			return nil, fs.ErrInvalid
		}
	}
	path := filepath.Join(strings.TrimPrefix(dir, volume), filepath.FromSlash(rel))
	for {
		part, rest, more := strings.Cut(path, string(filepath.Separator))
		if !more {
			break
		}
		before, err := root.Lstat(part)
		if err != nil || !before.IsDir() || evidenceLink(before) {
			return nil, fs.ErrInvalid
		}
		next, err := root.OpenRoot(part)
		if err != nil {
			return nil, err
		}
		root.Close()
		root, path = next, rest
		here, err := root.Stat(".")
		if err != nil || !os.SameFile(before, here) {
			return nil, fs.ErrInvalid
		}
	}
	before, err := root.Lstat(path)
	if err != nil || evidenceLink(before) || !before.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(before, info) || !singleLink(f, info) {
		f.Close()
		return nil, fs.ErrInvalid
	}
	return f, nil
}

// WarningFile checks the current bytes against the scan. DLLs have a stored digest;
// for programs and XML, repeat the relevant check on the very bytes being hashed.
func (r *Report) WarningFile(dir, rel, rule string) (kind string, size int64, digest string) {
	f, err := OpenEvidence(dir, rel)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() <= 0 || info.Size() > MaxDLL {
		return
	}
	hash := sha256.New()
	src := io.TeeReader(io.LimitReader(f, info.Size()+1), hash)
	prefix := int64(0)
	var expected string
	switch {
	case rule == RulePrograms:
		for _, p := range r.Programs {
			if p.Rel == rel {
				kind = p.Kind
				break
			}
		}
		switch kind {
		case "script", "shortcut":
			prefix = 256 << 10
		case "disguised":
			prefix = 4096
		default:
			return "", 0, ""
		}
	case rule == RuleFakeLetter && strings.EqualFold(filepath.Ext(rel), ".xml"):
		if info.Size() > maxXMLFile {
			return
		}
		kind, prefix = "xml", info.Size()
	default:
		for _, d := range r.DLLs {
			if d.Rel == rel {
				expected = d.SHA256
				break
			}
		}
		if expected == "" {
			return
		}
		kind = "dll"
	}
	b, err := io.ReadAll(io.LimitReader(src, prefix))
	if err != nil {
		return "", 0, ""
	}
	if kind != "dll" && !stillWarns(kind, rel, b) {
		return "", 0, ""
	}
	n, err := io.Copy(io.Discard, src)
	if err != nil || n+int64(len(b)) != info.Size() {
		return "", 0, ""
	}
	digest = hex.EncodeToString(hash.Sum(nil))
	if expected != "" && digest != expected {
		return "", 0, ""
	}
	return kind, info.Size(), digest
}

func stillWarns(kind, rel string, b []byte) bool {
	var check Report
	switch kind {
	case "xml":
		check.xmlTexts(b, rel, textDir(rel))
	case "disguised":
		return hasPE(b)
	default:
		check.Programs = []FileHit{rateScript(FileHit{Rel: rel, Kind: kind}, b)}
	}
	check.rate()
	return check.Level.AtLeast(Medium)
}
