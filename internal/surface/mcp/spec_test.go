package mcp

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/speccheck"
)

// MCP checks: every env parameter reads envDescription (14 §3), and every snake_case
// tool-like name in 13, 14, 15, 20, the tool descriptions, Instructions and the guide is a
// tool, a parameter or a parameter's value. The tools' groups, counts and annotations are
// TestToolGroups and TestToolsAndAnnotations.

// snake_case names that are none of those, each with a reason.
var toolNameExceptions = map[string]string{
	"list_unplayed": "not implemented (13 §1.2, 12 §3)",
}

// envDescription is what every env parameter reads (14 §3): short, because every tool
// repeats it in tools/list.
const envDescription = "Game Config (default: current)"

// 14 §3: every env parameter reads envDescription.
func TestSpecMCPEnvParameter(t *testing.T) {
	t.Parallel()
	const want = envDescription
	ex := speccheck.NewExceptions("envExceptions (internal/surface/mcp/spec_test.go)", envExceptions)
	n := 0
	for _, tl := range Tools() {
		f, ok := tl.in.FieldByName("Env")
		if !ok {
			continue
		}
		n++
		if got := f.Tag.Get("jsonschema"); got != want && !ex.Has(tl.name) {
			t.Errorf("14 §3: %s's env parameter reads %q; want %q", tl.name, got, want)
		}
	}
	if n < 30 {
		t.Fatalf("only %d tools have an env parameter", n)
	}
	for _, p := range ex.Stale() {
		t.Error(p)
	}
}

// Tools whose env parameter reads otherwise.
var envExceptions = map[string]string{
	"list_saves":   "env also keeps only that Game Config's saves (14 §2 list_saves), and the description says so",
	"get_save":     "open question: reads \"Game Config; default current\"; the documented wording is 2 bytes longer and tools/list (--tools all) is at its 48 KB budget (TestInitialContextBudget)",
	"check_links":  "open question: no description; adding one puts tools/list (--tools all) over its 48 KB budget (TestInitialContextBudget)",
	"repair_links": "open question: no description; adding one puts tools/list (--tools all) over its 48 KB budget (TestInitialContextBudget)",
}

var snakeRe = regexp.MustCompile(`\b[a-z]+(?:_[a-z]+)+\b`)

func TestSpecMCPToolNames(t *testing.T) {
	t.Parallel()
	known, verbs := map[string]bool{}, map[string]bool{}
	for _, d := range Catalog() {
		verb, _, _ := strings.Cut(d.Name, "_")
		verbs[verb] = true
		known[d.Name] = true
		for _, p := range d.Params {
			known[p.Name] = true
			for _, w := range snakeRe.FindAllString(p.Help, -1) {
				known[w] = true // an action or value the parameter lists
			}
		}
	}
	ex := speccheck.NewExceptions("toolNameExceptions (internal/surface/mcp/spec_test.go)", toolNameExceptions)
	var out []string
	for _, nn := range []string{"13", "14", "15", "20"} {
		docs, err := speccheck.SpecDocs(nn)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range docs {
			for _, l := range d.Lines {
				for _, s := range speccheck.Spans(l.Text) {
					// A span that starts with a tool-like word: `name` or `name key=value`.
					w := strings.Fields(s)
					if len(w) == 0 || !snakeRe.MatchString(w[0]) || snakeRe.FindString(w[0]) != w[0] {
						continue
					}
					out = append(out, toolNameProblem(w[0], l.Pos()+": "+nn, known, verbs, ex)...)
				}
			}
		}
	}
	for _, w := range []string{catalogTool, runReadTool, runChangeTool} {
		known[w] = true
	}
	texts := map[string]string{"Instructions": Instructions, "GroupedInstructions": GroupedInstructions}
	for _, tl := range groupedTools() {
		texts["the "+tl.Name+" description"] = tl.Description
	}
	for _, d := range Catalog() {
		texts["the "+d.Name+" description"] = d.Description
	}
	for _, topic := range cmds.GuideTopics() {
		g, _ := cmds.Guide(topic)
		texts["guide topic "+topic] = g
	}
	for where, text := range texts {
		for _, w := range snakeRe.FindAllString(text, -1) {
			out = append(out, toolNameProblem(w, where, known, verbs, ex)...)
		}
	}
	sort.Strings(out)
	for _, p := range slices.Compact(out) {
		t.Error(p)
	}
	for _, p := range ex.Stale() {
		t.Error(p)
	}
}

// toolNameProblem: a snake_case word that starts like a tool (its first part is a tool's
// first part: get_, list_, manage_, …) is a tool, a parameter or a listed value. Other
// snake_case words (JSON fields such as load_seconds) are not about tools.
func toolNameProblem(w, where string, known, verbs map[string]bool, ex *speccheck.Exceptions) []string {
	verb, _, _ := strings.Cut(w, "_")
	if !verbs[verb] || known[w] || ex.Has(w) {
		return nil
	}
	return []string{fmt.Sprintf("%s names %s, which is not an MCP tool, parameter or parameter value (14 §2; fix the name, or add an exception with the reason)", where, w)}
}

func TestSpecMCPDetection(t *testing.T) {
	t.Parallel()
	known, verbs := map[string]bool{"get_a": true, "dry_run": true}, map[string]bool{"get": true, "list": true}
	ex := speccheck.NewExceptions("x", map[string]string{"list_gone": "x"})
	var got []string
	for _, w := range []string{"get_a", "dry_run", "load_seconds", "list_gone", "get_gone"} {
		got = append(got, toolNameProblem(w, "x", known, verbs, ex)...)
	}
	if len(got) != 1 || len(ex.Stale()) != 0 {
		t.Errorf("tool names: %v %v", got, ex.Stale())
	}
}
