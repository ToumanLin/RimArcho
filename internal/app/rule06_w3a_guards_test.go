package app_test

import (
	"strings"
	"testing"
)

// 06 §3: loaded saves missing from Saves/ give one `saves:` line naming at most 3 (then
// "and N more"); pasted text has no Saves/ and gets none. Pasted text is labelled <text>.
func TestRule06W3ASavesLineCapAndPastedText(t *testing.T) {
	t.Parallel()
	e := listEnv(t)
	if out := e.MustRun("log", "--text", listLog); strings.Contains(out, "saves:") {
		t.Errorf("pasted text got a saves: line:\n%s", out)
	}
	rep, err := e.App.AnalyzeLogText(listLog)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Label != "<text>" {
		t.Errorf("pasted text labelled %q, want <text>", rep.Label)
	}

	var b strings.Builder
	for _, s := range []string{"S1", "S2", "S3", "S4", "S5"} {
		b.WriteString("Loading game from file " + s + " with mods:\n- Core\n\n")
	}
	writePlayerLog(e, b.String()+listLog)
	out := e.MustRun("log")
	if !strings.Contains(out, `this run loaded saves "S1", "S2", "S3", and 3 more, which are not in Saves/`) {
		t.Errorf("saves: line should name 3 and count the rest:\n%s", out)
	}
}
