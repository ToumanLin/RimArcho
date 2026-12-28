package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
)

// 17 §5.1: archo started from a Workshop folder prints one warning on stderr suggesting
// RimArcho.exe, and its stdout is the same as from anywhere else. 17 §2: a command's
// progress lines (progress: …) go to stderr.
func TestRule17WorkshopWarningAndProgressOnStderr(t *testing.T) {
	if !app.SelfUpdateSupported() {
		t.Skip("the Workshop-folder warning is Windows-only")
	}
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", filepath.Join(root, "local"))
	ap, err := app.Open(filepath.Join(root, "home"))
	if err != nil {
		t.Fatal(err)
	}
	defer ap.Close()
	progress := cmds.Progress
	defer func() { cmds.Progress = progress }()
	run := func(program string) (string, string) {
		ap.SelfProgram = program
		var out, errOut bytes.Buffer
		if code := runOpened(ap, nil, []string{"version"}, []string{"version"}, false, "", &out, &errOut); code != cmds.ExitOK {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		return out.String(), errOut.String()
	}
	plainOut, plainErr := run(filepath.Join(root, "RimArcho"))
	wsOut, wsErr := run(filepath.Join(root, "Steam", "steamapps", "workshop", "content", "294100", "3835688284"))
	if strings.Contains(plainErr, "warning:") {
		t.Errorf("a warning outside a Workshop folder: %q", plainErr)
	}
	if strings.Count(wsErr, "warning:") != 1 || !strings.Contains(wsErr, "RimArcho.exe") {
		t.Errorf("from a Workshop folder, stderr %q: want one warning suggesting RimArcho.exe", wsErr)
	}
	if wsOut != plainOut {
		t.Errorf("stdout differs in a Workshop folder:\n%q\n%q", wsOut, plainOut)
	}
	var out, errOut bytes.Buffer
	runOpened(ap, nil, []string{"version"}, []string{"version"}, false, "", &out, &errOut)
	out.Reset()
	errOut.Reset()
	cmds.Progress("progress: rule17 line")
	if !strings.Contains(errOut.String(), "progress: rule17 line") || out.Len() != 0 {
		t.Errorf("progress line: stdout %q, stderr %q; want it on stderr only", out.String(), errOut.String())
	}
}
