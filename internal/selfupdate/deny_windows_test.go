package selfupdate

import (
	"os/exec"
	"os/user"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// denyNewFiles takes this user's right to add files to dir, or to delete from it, as the VM
// round did; the files in it can still be moved out.
func denyNewFiles(t *testing.T, dir string) {
	t.Helper()
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	if out, err := hide.Cmd(exec.Command("icacls", dir, "/deny", "*"+u.Uid+":(DC,WD,AD)")).CombinedOutput(); err != nil {
		t.Skipf("icacls: %v %s", err, out)
	}
	t.Cleanup(func() { hide.Cmd(exec.Command("icacls", dir, "/remove:d", "*"+u.Uid)).Run() })
}
