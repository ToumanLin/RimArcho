package harmony

import (
	"slices"
	"strings"
	"testing"
)

// specDefaultSkip is the skip list of 05 §5.3: library DLLs whose Harmony facts are not the
// Mod's own (their TypeDefs are still indexed). Changing DefaultSkip changes which Mods'
// patches count, so a change here is made on purpose, together with DefaultSkip.
var specDefaultSkip = []string{
	"0harmony.dll", "harmony.dll", "harmonylib.dll", "hugslib.dll", "0multiplayerapi.dll", "0prepatcherapi.dll",
	"mono.cecil*.dll", "system.*.dll", "microsoft.*.dll", "newtonsoft.json.dll", "unityengine*.dll", "assembly-csharp*.dll",
}

// 05 §5.3 "Skip list": DefaultSkip is exactly specDefaultSkip, names DLLs only, with no
// duplicates (case-insensitive).
func TestSpecDefaultSkip(t *testing.T) {
	t.Parallel()
	for _, p := range listParity(specDefaultSkip, DefaultSkip) {
		t.Errorf("05 §5.3 skip list: %s harmony.DefaultSkip", p)
	}
	seen := map[string]bool{}
	for _, s := range DefaultSkip {
		k := strings.ToLower(s)
		if !strings.HasSuffix(k, ".dll") || seen[k] {
			t.Errorf("DefaultSkip: %q is not a DLL name or is listed twice", s)
		}
		seen[k] = true
	}
}

// listParity names what one list has and the other lacks.
func listParity(want, code []string) []string {
	var out []string
	for _, c := range code {
		if !slices.Contains(want, c) {
			out = append(out, c+" is not in specDefaultSkip; it is in")
		}
	}
	for _, d := range want {
		if !slices.Contains(code, d) {
			out = append(out, d+" is in specDefaultSkip, but it is not in")
		}
	}
	return out
}

func TestSpecListParityDetection(t *testing.T) {
	t.Parallel()
	if got := listParity([]string{"a", "b"}, []string{"b", "c"}); len(got) != 2 {
		t.Errorf("%v", got)
	}
}
