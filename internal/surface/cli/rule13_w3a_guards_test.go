package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/oplog"
)

// 13 §3.3: success prints to stdout (exit 0); an error prints error: on stderr (exit 1); a
// usage error prints usage: on stderr (exit 2), and stdout stays empty for both.
func TestRule13ExitCodesAndStreams(t *testing.T) {
	t.Setenv("RIMARCHO_HOME", filepath.Join(t.TempDir(), "home"))
	t.Setenv(oplog.EnvVar, "")
	for _, c := range []struct {
		argv   []string
		code   int
		stderr string
	}{
		{[]string{"ops"}, 0, ""},
		{[]string{"ops", "--op", "no-such-op"}, 2, "usage:"},
		{[]string{"mod", "pkg:no.such.mod"}, 1, "error:"},
	} {
		var out, errOut strings.Builder
		code := Run(c.argv, &out, &errOut)
		ok := code == c.code
		if c.stderr == "" {
			ok = ok && out.Len() > 0 && errOut.Len() == 0
		} else {
			ok = ok && out.Len() == 0 && strings.Contains(errOut.String(), c.stderr)
		}
		if !ok {
			t.Errorf("archo %s: exit %d\nstdout:\n%s\nstderr:\n%s", strings.Join(c.argv, " "), code, out.String(), errOut.String())
		}
	}
}

// 13 §1.3: a plain command's process writes its operation-log rows with origin cli, and an
// origin inherited through ARCHO_ORIGIN wins over it.
func TestRule13CommandProcessOriginIsCLI(t *testing.T) {
	t.Setenv("RIMARCHO_HOME", filepath.Join(t.TempDir(), "home"))
	t.Setenv(oplog.EnvVar, "")
	os.Unsetenv(oplog.EnvVar)
	var out, errOut strings.Builder
	if code := Run([]string{"ops"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out.String(), errOut.String())
	}
	if got := os.Getenv(oplog.EnvVar); got != oplog.CLI {
		t.Fatalf("origin %q, want cli", got)
	}
	t.Setenv(oplog.EnvVar, oplog.Agent)
	if code := Run([]string{"ops"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d\n%s", code, errOut.String())
	}
	if got := os.Getenv(oplog.EnvVar); got != oplog.Agent {
		t.Fatalf("inherited origin replaced by %q", got)
	}
}
