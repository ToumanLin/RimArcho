package store

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// 04 §4 "Schema and upgrades": store.upgrades has one step per schema since the first
// release, FirstReleaseSchema+1 … SchemaVersion, in order, and each step's comment in
// store.go says "N → N+1: what it adds" so the step list lives next to the code.
func TestSpecSchemaUpgrades(t *testing.T) {
	t.Parallel()
	if len(upgrades) != SchemaVersion-FirstReleaseSchema {
		t.Fatalf("store.upgrades has %d steps for schema %d..%d; add one step per SchemaVersion bump", len(upgrades), FirstReleaseSchema, SchemaVersion)
	}
	src, err := os.ReadFile("store.go")
	if err != nil {
		t.Fatal(err)
	}
	got, err := upgradeStepsCommented(string(src))
	if err != nil {
		t.Fatalf("store.go: %v", err)
	}
	for _, p := range upgradeStepProblems(got, FirstReleaseSchema, SchemaVersion) {
		t.Errorf("store.go: %s", p)
	}
}

var upgradesBlockRe = regexp.MustCompile(`(?s)var upgrades = \[\]func[^{]*\{\n(.*?)\n\}`)
var upgradeStepLineRe = regexp.MustCompile(`^\s*\w+,\s*// (\d+) → (\d+): \S`)

// upgradeStepsCommented reads the schema each line of the upgrades literal creates from its
// "// N → N+1: what" comment; a line without such a comment is an error.
func upgradeStepsCommented(src string) ([]int, error) {
	m := upgradesBlockRe.FindStringSubmatch(src)
	if m == nil {
		return nil, fmt.Errorf("no `var upgrades = []func…{` literal")
	}
	var out []int
	for _, line := range strings.Split(m[1], "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		s := upgradeStepLineRe.FindStringSubmatch(line)
		if s == nil {
			return nil, fmt.Errorf("upgrade step %q has no \"// N → N+1: what it adds\" comment", strings.TrimSpace(line))
		}
		from, _ := strconv.Atoi(s[1])
		to, _ := strconv.Atoi(s[2])
		if to != from+1 {
			return nil, fmt.Errorf("upgrade step %q: %d → %d is not one version", strings.TrimSpace(line), from, to)
		}
		out = append(out, to)
	}
	return out, nil
}

func upgradeStepProblems(got []int, first, last int) []string {
	var out []string
	want := map[int]bool{}
	for v := first + 1; v <= last; v++ {
		want[v] = true
	}
	for i, n := range got {
		if !want[n] {
			out = append(out, fmt.Sprintf("step to %d is commented, but store.upgrades creates schema %d..%d", n, first+1, last))
		}
		if i > 0 && n <= got[i-1] {
			out = append(out, fmt.Sprintf("step to %d is listed after %d; keep the steps in order", n, got[i-1]))
		}
		delete(want, n)
	}
	for v := first + 1; v <= last; v++ {
		if want[v] {
			out = append(out, fmt.Sprintf("step to %d (store.upgrades[%d]) has no \"%d → %d: what it adds\" comment", v, v-first-1, v-1, v))
		}
	}
	return out
}

func TestSpecSchemaUpgradesDetection(t *testing.T) {
	t.Parallel()
	src := "var upgrades = []func(tx *sql.Tx) error{\n\ta, // 29 → 30: x\n\tb, // 30 → 31: y, 05 §1\n\n\tc, // 32 → 33: z\n}\n"
	got, err := upgradeStepsCommented(src)
	if err != nil || fmt.Sprint(got) != "[30 31 33]" {
		t.Fatalf("%v %v", got, err)
	}
	if p := upgradeStepProblems(got, 29, 33); len(p) != 1 || !strings.Contains(p[0], "to 32") {
		t.Errorf("%v", p)
	}
	if p := upgradeStepProblems([]int{30, 32, 31, 34}, 29, 32); len(p) != 2 {
		t.Errorf("%v", p)
	}
	if _, err := upgradeStepsCommented("var upgrades = []func() error{\n\ta, // 29 → 30\n}\n"); err == nil {
		t.Error("a step without what it adds passed")
	}
	if _, err := upgradeStepsCommented("var upgrades = []func() error{\n\ta, // 29 → 31: x\n}\n"); err == nil {
		t.Error("a step over two versions passed")
	}
}
