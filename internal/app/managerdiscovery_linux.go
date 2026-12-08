package app

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Linux finds manager installs the way Windows does, from what the system already knows:
// running processes (/proc) and launchers (.desktop files). There is no record of programs
// a user has run, like Windows' MuiCache, so managerRanFolders finds nothing.

func managerProcessFolders() []string { return managerProcessFoldersAt("/proc") }
func managerRanFolders() []string     { return nil }
func managerShortcutFolders() []string {
	return managerDesktopFolders(desktopFileDirs(os.Getenv("HOME"), os.Getenv("XDG_DATA_HOME"), os.Getenv("XDG_DATA_DIRS")))
}

// managerNamed is the folder a manager runs from when one of a process's or launcher's
// paths names it: the executable's folder (RimSort.bin, an AppImage), or the folder named
// for the manager a script runs from (python …/RimCrow/main.py). "" when none does.
func managerNamed(p string) string {
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) {
		return ""
	}
	if managerExe(filepath.Base(p)) {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
		return filepath.Dir(p)
	}
	for d := filepath.Dir(p); d != filepath.Dir(d); d = filepath.Dir(d) {
		if managerExe(filepath.Base(d)) {
			return d
		}
	}
	return ""
}

// managerProcessFoldersAt reads a proc tree (synthetic in tests): each process's
// executable, its AppImage, its arguments and its working folder, at most 5,000 processes.
func managerProcessFoldersAt(proc string) []string {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(d string) bool {
		if d == "" {
			return false
		}
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
		return true
	}
	n := 0
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err != nil || pid <= 0 {
			continue
		}
		if n++; n > 5000 {
			break
		}
		dir := filepath.Join(proc, e.Name())
		exe, err := os.Readlink(filepath.Join(dir, "exe"))
		if err != nil {
			continue // another user's, or a kernel thread
		}
		if add(managerNamed(strings.TrimSuffix(exe, " (deleted)"))) {
			continue
		}
		if env, err := os.ReadFile(filepath.Join(dir, "environ")); err == nil {
			found := false
			for _, kv := range bytes.Split(env, []byte{0}) {
				if v, ok := bytes.CutPrefix(kv, []byte("APPIMAGE=")); ok {
					found = add(managerNamed(string(v)))
				}
			}
			if found {
				continue
			}
		}
		line, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
		args := bytes.Split(bytes.TrimRight(line, "\x00"), []byte{0})
		found := false
		for i, a := range args {
			if i > 4 {
				break
			}
			if found = add(managerNamed(string(a))); found {
				break
			}
		}
		if !found && len(args) > 0 && strings.HasPrefix(filepath.Base(string(args[0])), "python") {
			// python -m app, started in the manager's folder
			if cwd, err := os.Readlink(filepath.Join(dir, "cwd")); err == nil {
				add(managerNamed(cwd))
			}
		}
	}
	return out
}

// desktopFileDirs are the folders launchers live in: the user's and the system's
// applications folders (XDG data directories) and the desktop.
func desktopFileDirs(home, dataHome, dataDirs string) []string {
	var out []string
	if !filepath.IsAbs(dataHome) && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	if dataHome != "" {
		out = append(out, filepath.Join(dataHome, "applications"))
	}
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, d := range strings.Split(dataDirs, ":") {
		if filepath.IsAbs(d) {
			out = append(out, filepath.Join(d, "applications"))
		}
	}
	if home != "" {
		out = append(out, filepath.Join(home, "Desktop"))
	}
	return out
}

// managerDesktopFolders reads the .desktop launchers whose file name or Name names a
// manager (at most 200 files per folder, 64 KB each) without starting anything: the
// launcher's working folder (Path=), else its program's folder (Exec=).
func managerDesktopFolders(dirs []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, dir := range dirs {
		ents, _ := os.ReadDir(dir)
		n := 0
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".desktop") {
				continue
			}
			if n++; n > 200 {
				break
			}
			d := desktopManagerFolder(filepath.Join(dir, e.Name()))
			if d != "" && !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	return out
}

func desktopManagerFolder(file string) string {
	if st, err := os.Stat(file); err != nil || st.Size() > 64<<10 {
		return ""
	}
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	v := map[string]string{}
	in := false
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if strings.HasPrefix(line, "[") {
			in = line == "[Desktop Entry]"
			continue
		}
		if k, val, ok := strings.Cut(line, "="); ok && in {
			if _, dup := v[k]; !dup {
				v[k] = strings.TrimSpace(val)
			}
		}
	}
	exec := desktopExecProgram(v["Exec"])
	named := managerExe(strings.TrimSuffix(filepath.Base(file), ".desktop")) || managerExe(strings.ReplaceAll(v["Name"], " ", "")) || managerNamed(exec) != "" || managerNamed(v["Path"]) != ""
	if !named {
		return ""
	}
	if p := v["Path"]; filepath.IsAbs(p) {
		// Path is a folder: the manager's own when its name or a parent's says so
		if managerExe(filepath.Base(p)) {
			return filepath.Clean(p)
		}
		if d := managerNamed(p); d != "" {
			return d
		}
		return filepath.Clean(p)
	}
	if d := managerNamed(exec); d != "" {
		return d
	}
	if filepath.IsAbs(exec) {
		return filepath.Dir(exec)
	}
	return ""
}

// desktopExecProgram is the first absolute path in an Exec line (after env VAR=x or a
// launcher such as python3): Exec="/opt/Rim Sort/RimSort.bin" %U gives the quoted path.
func desktopExecProgram(line string) string {
	var args []string
	var b strings.Builder
	quoted, started := false, false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '"':
			quoted, started = !quoted, true
		case c == '\\' && quoted && i+1 < len(line):
			i++
			b.WriteByte(line[i])
		case c == ' ' && !quoted:
			if started {
				args = append(args, b.String())
				b.Reset()
				started = false
			}
		default:
			b.WriteByte(c)
			started = true
		}
	}
	if started {
		args = append(args, b.String())
	}
	for _, a := range args {
		if filepath.IsAbs(a) {
			return a
		}
	}
	return ""
}
