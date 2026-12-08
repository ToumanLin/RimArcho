package app

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// procargs builds a synthetic kern.procargs2 buffer: argc, the program path, padding, the
// arguments and an environment.
func procargs(exe string, args ...string) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(args)))
	b = append(b, exe...)
	b = append(b, 0, 0, 0, 0)
	for _, a := range args {
		b = append(append(b, a...), 0)
	}
	return append(b, "HOME=/Users/p\x00PATH=/usr/bin\x00"...)
}

// TestRule07MacManagerDiscovery: on macOS a manager's install is found as on Windows and
// Linux (07 §6.2), from running processes and from apps in the Applications folders: a
// RimSort.app or RimCrow.app's Contents/MacOS folder (and a manager-named folder holding the
// app), a program inside a folder named for the manager, or a script such a folder holds
// (python3 …/RimCrow/main.py). Other programs, other apps and the environment are ignored.
func TestRule07MacManagerDiscovery(t *testing.T) {
	exe, argv := procargsArgv(procargs("/usr/bin/python3", "python3", "-u", "/Users/p/Downloads/RimCrow/main.py"))
	if exe != "/usr/bin/python3" || !reflect.DeepEqual(argv, []string{"python3", "-u", "/Users/p/Downloads/RimCrow/main.py"}) {
		t.Fatalf("procargs2: %q %q", exe, argv)
	}
	if exe, argv := procargsArgv([]byte{1, 0}); exe != "" || argv != nil {
		t.Fatalf("short buffer: %q %q", exe, argv)
	}

	root := t.TempDir()
	P := func(s string) string { return filepath.Join(root, filepath.FromSlash(s)) }
	for _, c := range []struct {
		exe  string
		args []string
		want []string
	}{
		{P("/Applications/RimSort.app/Contents/MacOS/RimSort"), []string{P("/Applications/RimSort.app/Contents/MacOS/RimSort")}, []string{P("/Applications/RimSort.app/Contents/MacOS")}},
		{P("/Users/p/Downloads/RimCrow/RimCrow.app/Contents/MacOS/main"), nil, []string{P("/Users/p/Downloads/RimCrow/RimCrow.app/Contents/MacOS"), P("/Users/p/Downloads/RimCrow")}},
		{P("/usr/bin/python3"), []string{"python3", "-u", P("/Users/p/Downloads/RimCrow/main.py")}, []string{P("/Users/p/Downloads/RimCrow")}},
		{P("/opt/homebrew/bin/python3.13"), []string{"python3", P("/Users/p/src/RimSort/app/__main__.py")}, []string{P("/Users/p/src/RimSort")}},
		{P("/Applications/Safari.app/Contents/MacOS/Safari"), []string{P("/Applications/Safari.app/Contents/MacOS/Safari")}, nil},
		{P("/usr/bin/python3"), []string{"python3", "a", "b", "c", "d", "e", P("/x/RimSort/main.py")}, nil}, // past the fifth argument
	} {
		if got := macProcessManagerFolders(c.exe, c.args); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %q: %q, want %q", c.exe, c.args, got, c.want)
		}
	}

	apps := t.TempDir()
	for _, d := range []string{"RimSort.app/Contents/MacOS", "Safari.app/Contents/MacOS", "RimCrow/RimCrow.app/Contents/MacOS", "Utilities/Terminal.app"} {
		if err := os.MkdirAll(filepath.Join(apps, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{filepath.Join(apps, "RimCrow", "RimCrow.app", "Contents", "MacOS"), filepath.Join(apps, "RimCrow"), filepath.Join(apps, "RimSort.app", "Contents", "MacOS")}
	if got := macAppManagerFolders([]string{apps, filepath.Join(apps, "missing")}); !reflect.DeepEqual(got, want) {
		t.Fatalf("apps %q, want %q", got, want)
	}
}
