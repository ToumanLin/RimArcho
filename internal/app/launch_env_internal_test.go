package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 09 §2: the environment entries of a launch reach the program beside the inherited ones.
func TestLaunchEnvironmentReachesTheProgram(t *testing.T) {
	if out := os.Getenv("RIMARCHO_TEST_LAUNCH_OUT"); out != "" {
		os.WriteFile(out, []byte(os.Getenv("SteamAppId")+" "+os.Getenv("RIMARCHO_TEST_OTHER")), 0o644)
		return
	}
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("RIMARCHO_TEST_LAUNCH_OUT", out) // inherited
	done, err := startReapedTo(os.Args[0], []string{"-test.run=^TestLaunchEnvironmentReachesTheProgram$"}, t.TempDir(), nil, "", "SteamAppId=294100", "RIMARCHO_TEST_OTHER=x")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the program did not end")
	}
	if b, err := os.ReadFile(out); err != nil || string(b) != "294100 x" {
		t.Fatalf("the program saw %q %v", b, err)
	}
}
