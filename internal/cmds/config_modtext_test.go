package cmds_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §6.1: suggested names serve only Chinese players, so `config get` lists modtext.show and
// modtext.file only when they differ from the default, which keeps the full list within 40
// lines (13 I5); `config get modtext.show` shows it either way (47da152d).
func TestRule07SuggestedNamesSettingsListedWhenChanged(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	listed := func(out, key string) bool {
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), key+":") {
				return true
			}
		}
		return false
	}
	out := e.MustRun("config", "get")
	if listed(out, "modtext.show") || listed(out, "modtext.file") {
		t.Fatalf("the defaults are listed:\n%s", out)
	}
	if one := e.MustRun("config", "get", "modtext.show"); !listed(one, "modtext.show") {
		t.Fatalf("config get modtext.show:\n%s", one)
	}
	file := filepath.Join(t.TempDir(), "names.json")
	if err := os.WriteFile(file, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.MustRun("config", "set", "modtext.show", "on")
	e.MustRun("config", "set", "modtext.file", file)
	out = e.MustRun("config", "get")
	if !listed(out, "modtext.show") || !listed(out, "modtext.file") {
		t.Fatalf("changed settings are not listed:\n%s", out)
	}
}
