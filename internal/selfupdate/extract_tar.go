package selfupdate

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ExtractTarGz is ExtractLayout for the Linux release tarball (scripts/releasetar): the
// same path rules, size limits and required programs. Only regular files and folders
// are accepted; a file keeps its executable bit, and the required programs always have it.
func ExtractTarGz(archive, dir string, layout Layout) (err error) {
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(dir))
		}
	}()
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("release archive is not gzip: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var total int64
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("release archive: %w", err)
		}
		name, err := extractName(h.Name, layout.Files)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if name != "" {
				if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(name)), 0o755); err != nil {
					return err
				}
			}
			continue
		case tar.TypeReg:
		default:
			return fmt.Errorf("archive entry %q is not a regular file or folder", h.Name)
		}
		if name == "" {
			return fmt.Errorf("archive entry %q has no name", h.Name)
		}
		if h.Size > maxDownload {
			return fmt.Errorf("archive entry %q exceeds 200 mb", h.Name)
		}
		if total += h.Size; total > 500<<20 {
			return errors.New("extracted archive exceeds 500 mb")
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if h.Mode&0o111 != 0 || slices.Contains(layout.Required, name) {
			mode = 0o755
		}
		if err := writeTarFile(tr, target, h.Size, mode); err != nil {
			return err
		}
	}
	for _, file := range layout.Required {
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file)))
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("release archive is missing program %q", file)
		}
	}
	return nil
}

func writeTarFile(r io.Reader, target string, size int64, mode os.FileMode) error {
	w, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(w, io.LimitReader(r, size))
	closeErr := w.Close()
	if copyErr == nil && n != size {
		copyErr = fmt.Errorf("archive entry %s is cut short", strings.TrimPrefix(target, filepath.Dir(target)+string(filepath.Separator)))
	}
	if err := errors.Join(copyErr, closeErr); err != nil {
		return err
	}
	return os.Chmod(target, mode) // the umask may have narrowed it
}
