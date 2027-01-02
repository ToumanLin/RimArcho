package cli

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule04LowRightsFromFolder: 04 §4 (GitHub #114): a program in a folder with a low
// mandatory label runs with low rights, and lowRights sees it; the same program elsewhere
// does not.
func TestRule04LowRightsFromFolder(t *testing.T) {
	if os.Getenv("ARCHO_TEST_LOW_RIGHTS") == "1" {
		if lowRights() {
			os.Stdout.WriteString("low rights\n")
		} else {
			os.Stdout.WriteString("usual rights\n")
		}
		return
	}
	dir := filepath.Join(t.TempDir(), "low")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := hide.Cmd(exec.Command("icacls", dir, "/setintegritylevel", "(OI)(CI)L")).CombinedOutput(); err != nil {
		t.Skipf("this account cannot label a folder: %v %s", err, out)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	low := filepath.Join(dir, "low.exe")
	in, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(low)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	for exe, want := range map[string]string{low: "low rights", self: "usual rights"} {
		cmd := hide.Cmd(exec.Command(exe, "-test.run=^TestRule04LowRightsFromFolder$"))
		cmd.Env = append(os.Environ(), "ARCHO_TEST_LOW_RIGHTS=1")
		got, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(got), want) {
			t.Errorf("%s: want %q, got %v %s", filepath.Base(exe), want, err, got)
		}
	}
}

// TestRule04LowRightsRepair: 04 §4 (GitHub #114, #125): the repair finds a mark that is on the
// programs alone, and one the folder gives them, and takes it off both programs and no other
// file. icacls runs here without the permission prompt.
func TestRule04LowRightsRepair(t *testing.T) {
	icacls := func(args ...string) {
		t.Helper()
		if out, err := hide.Cmd(exec.Command("icacls", args...)).CombinedOutput(); err != nil {
			t.Skipf("this account cannot label files: %v %s", err, out)
		}
	}
	for _, fromFolder := range []bool{false, true} {
		dir := filepath.Join(t.TempDir(), "Rim Archo")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		names := []string{"RimArcho.exe", "archo.exe", "other.exe"}
		if fromFolder {
			icacls(dir, "/setintegritylevel", "(OI)(CI)L")
		}
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if !fromFolder {
				icacls(filepath.Join(dir, n), "/setintegritylevel", "L")
			}
		}
		exe := filepath.Join(dir, names[0])
		if _, inherited := label(exe); !lowLabel(exe) || inherited != fromFolder {
			t.Fatalf("from folder %v: low %v, inherited %v", fromFolder, lowLabel(exe), inherited)
		}
		cmd := hide.Cmd(exec.Command("icacls"))
		cmd.SysProcAttr.CmdLine = "icacls " + repairArgs(exe)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", cmd.SysProcAttr.CmdLine, err, out)
		}
		if lowLabel(exe) || lowLabel(filepath.Join(dir, "archo.exe")) {
			t.Errorf("from folder %v: a program is still marked", fromFolder)
		}
		if !fromFolder && !lowLabel(filepath.Join(dir, "other.exe")) {
			t.Error("changed a file that is not RimArcho's")
		}
	}
}
