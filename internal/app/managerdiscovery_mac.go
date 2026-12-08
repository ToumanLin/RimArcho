package app

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
)

// macOS finds manager installs the way Windows and Linux do, from what the system already
// knows: running processes (sysctl's kern.procargs2, managerdiscovery_darwin.go) and the apps
// in the Applications folders. The parsers here take synthetic input, so they are tested on
// any system. There is no readable record of programs a user has run (LaunchServices keeps
// it private), and a process's working folder needs libproc, so python started inside a
// manager's folder without naming it is not found.

// procargsArgv reads kern.procargs2: argc (32-bit, host order), the path the program was
// started from, padding NULs, then argc arguments (then the environment, not read).
func procargsArgv(b []byte) (exe string, argv []string) {
	if len(b) < 4 {
		return "", nil
	}
	argc := int(binary.LittleEndian.Uint32(b)) // Apple silicon and Intel Macs are little-endian
	b = b[4:]
	i := bytes.IndexByte(b, 0)
	if i < 0 {
		return string(b), nil
	}
	exe, b = string(b[:i]), b[i:]
	b = bytes.TrimLeft(b, "\x00")
	for len(argv) < argc && len(b) > 0 {
		j := bytes.IndexByte(b, 0)
		if j < 0 {
			argv = append(argv, string(b))
			break
		}
		argv = append(argv, string(b[:j]))
		b = b[j+1:]
	}
	return exe, argv
}

// macProcessManagerFolders are the manager folders one process's program or first
// arguments name (managerNamed): a bundled manager's Contents/MacOS folder, with the folder
// holding the .app when that one is named for a manager (a portable copy in ~/Downloads/
// RimCrow), or the folder a script runs from (python3 …/RimCrow/main.py).
func macProcessManagerFolders(exe string, argv []string) []string {
	if d := macManagerNamed(exe); len(d) > 0 {
		return d
	}
	for i, a := range argv {
		if i > 4 {
			break
		}
		if d := macManagerNamed(a); len(d) > 0 {
			return d
		}
	}
	return nil
}

// macManagerNamed is managerNamed, with an .app bundle's program read as the bundle: its
// Contents/MacOS folder, and the folder holding the bundle when that is named for a manager.
func macManagerNamed(p string) []string {
	if bundle, ok := appBundleOf(p); ok {
		name := strings.TrimSuffix(filepath.Base(bundle), filepath.Ext(bundle))
		if !managerExe(name) && !managerExe(filepath.Base(p)) {
			return nil
		}
		out := []string{filepath.Join(bundle, "Contents", "MacOS")}
		for d := filepath.Dir(bundle); d != filepath.Dir(d); d = filepath.Dir(d) {
			if managerExe(filepath.Base(d)) {
				out = append(out, d)
				break
			}
		}
		return out
	}
	if d := managerNamed(p); d != "" {
		return []string{d}
	}
	return nil
}

// appBundleOf is the .app bundle p is inside (/Applications/RimSort.app for
// /Applications/RimSort.app/Contents/MacOS/RimSort), or p itself when it is one.
func appBundleOf(p string) (string, bool) {
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) {
		return "", false
	}
	for d := p; d != filepath.Dir(d); d = filepath.Dir(d) {
		if strings.EqualFold(filepath.Ext(d), ".app") {
			return d, true
		}
	}
	return "", false
}

// macAppManagerFolders are the manager apps in the given Applications folders (at most 500
// entries each, nothing started): each RimSort.app, RimCrow.app or RimModManager.app's
// Contents/MacOS folder, and a manager-named folder holding one.
func macAppManagerFolders(dirs []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(d string) {
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	for _, dir := range dirs {
		ents, _ := os.ReadDir(dir)
		for i, e := range ents {
			if i >= 500 {
				break
			}
			name := e.Name()
			switch {
			case strings.EqualFold(filepath.Ext(name), ".app") && managerExe(strings.TrimSuffix(name, filepath.Ext(name))):
				for _, d := range macManagerNamed(filepath.Join(dir, name)) {
					add(d)
				}
			case e.IsDir() && managerExe(name):
				// a folder named for a manager holding its app: /Applications/RimSort/RimSort.app
				inner, _ := os.ReadDir(filepath.Join(dir, name))
				for j, f := range inner {
					if j >= 50 {
						break
					}
					if strings.EqualFold(filepath.Ext(f.Name()), ".app") {
						for _, d := range macManagerNamed(filepath.Join(dir, name, f.Name())) {
							add(d)
						}
					}
				}
			}
		}
	}
	return out
}
