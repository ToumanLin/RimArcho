package inhibit

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestSessionRealMacAssertion takes and releases a real IOKit power assertion; it runs only
// with RIMARCHO_INHIBIT_REAL=1 (it keeps the Mac awake for a moment). `pmset -g assertions`
// lists it under this process with RimArcho's name and the reason, and not after Release.
func TestSessionRealMacAssertion(t *testing.T) {
	if os.Getenv("RIMARCHO_INHIBIT_REAL") != "1" {
		t.Skip("set RIMARCHO_INHIBIT_REAL=1 on a Mac")
	}
	list := func() string {
		b, _ := exec.Command("/usr/bin/pmset", "-g", "assertions").Output()
		return string(b)
	}
	const name = `RimArcho-test: uninstalling; "test"`
	b, err := Session("RimArcho-test", `uninstalling; "test"`)
	if err != nil {
		t.Fatal(err)
	}
	held := list()
	if !b.Held() || !strings.Contains(held, "PreventUserIdleSystemSleep named: \""+name) {
		t.Fatalf("assertion not listed:\n%s", held)
	}
	b.Release()
	b.Release()
	if strings.Contains(list(), name) {
		t.Fatal("assertion still listed after Release")
	}
}
