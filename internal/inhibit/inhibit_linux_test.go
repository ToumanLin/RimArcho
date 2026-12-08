package inhibit

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestSessionRealLogind takes and releases a real logind block; it runs only with
// RIMARCHO_INHIBIT_REAL=1, in a VM's desktop session (it touches the machine's session).
func TestSessionRealLogind(t *testing.T) {
	if os.Getenv("RIMARCHO_INHIBIT_REAL") != "1" {
		t.Skip("set RIMARCHO_INHIBIT_REAL=1 in a VM")
	}
	list := func() string {
		b, _ := hide.Cmd(exec.Command("systemd-inhibit", "--list", "--no-pager")).Output()
		return string(b)
	}
	errLogind := logind(&Blocker{}, "RimArcho-probe", "probe")
	t.Logf("logind alone: %v", errLogind)
	b, err := Session("RimArcho-test", "uninstalling; test")
	if err != nil {
		t.Fatal(err)
	}
	held := list()
	t.Logf("held:\n%s", held)
	// logind lists its own lock by RimArcho's name; GNOME's session manager turns its
	// logout block into one of its own ("user session inhibited")
	if !strings.Contains(held, "RimArcho-test") && !strings.Contains(held, "user session inhibited") {
		t.Fatal("logind does not list the block")
	}
	b.Release()
	if strings.Contains(list(), "RimArcho-test") {
		t.Fatal("the block outlived Release")
	}
}
