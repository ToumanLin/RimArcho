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
