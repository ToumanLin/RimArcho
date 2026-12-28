package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// 02 §6: a link in Mods/ whose target cannot be read (another Windows account's RimArcho on
// the same game folder) still refuses the uninstall, and the message says that removing the
// Game Configs of that game here helps; any other failure is told as it is.
func TestUninstallNamesTheGameConfigToRemove(t *testing.T) {
	t.Parallel()
	game, other := realOrAbs(t.TempDir()), realOrAbs(t.TempDir())
	envs := []*env.Environment{{Name: "main", GameRoot: game}, {Name: "copy", GameRoot: other}, {Name: "test", GameRoot: game}}
	got := linkProblem(&unreadableLink{Path: "P", Game: game, Reason: "access denied"}, envs)
	if !strings.Contains(got, "remove the Game Config main, test here first") || !strings.Contains(got, "access denied") {
		t.Fatal(got)
	}
	if got = linkProblem(errors.New("disk gone"), envs); got != "disk gone" {
		t.Fatal(got)
	}
	if got = linkProblem(&unreadableLink{Path: "P", Game: other, Reason: "x"}, nil); !strings.Contains(got, "Can't rule out an incoming link at P") {
		t.Fatal(got)
	}
}
