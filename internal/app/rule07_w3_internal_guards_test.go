package app

// Wave-3 internal guards for 07 rules (docs/prune/wave3/w3-07-08.tsv).

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 07 §5.2: copy-local --git commits the exact copy (line endings untouched, ignored files
// included) as RimArcho <rimarcho@localhost> with the fixed message "Baseline: copy of
// <name> (#<origin>)".
func TestRule07GitBaselineIdentityAndMessage(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	for name, body := range map[string]string{"About.txt": "one\r\ntwo\r\n", ".gitignore": "skip.txt\n", "skip.txt": "kept\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := gitBaseline(dir, "Example Mod", "123456"); err != nil {
		t.Fatal(err)
	}
	rule07Git := func(args ...string) string {
		cmd := testhide.Cmd(exec.Command("git", args...))
		cmd.Dir = dir
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return string(b)
	}
	if got := strings.TrimSpace(rule07Git("log", "-1", "--format=%an <%ae>|%s")); got != "RimArcho <rimarcho@localhost>|Baseline: copy of Example Mod (#123456)" {
		t.Fatalf("baseline commit: %q", got)
	}
	if got := rule07Git("cat-file", "-p", "HEAD:About.txt"); got != "one\r\ntwo\r\n" {
		t.Fatalf("committed bytes changed: %q", got)
	}
	if got := strings.TrimSpace(rule07Git("ls-files", "skip.txt")); got != "skip.txt" {
		t.Fatalf("ignored file not committed: %q", got)
	}
}
