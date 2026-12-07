package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §7 rule 6: finding codes, #ids, decl and lineage stay out of the pages outside
// technical information: the editor, Can it run, the Mod library and Start, drawn on a home
// with problems, show none of them. The details' Archo ID field (16 §4.1) is the one place
// an Archo ID is shown on purpose.
func TestRule167W3PagesHideDeveloperTerms(t *testing.T) {
	m := rule164W2Model(t)
	words := regexp.MustCompile(`(?i)\b(decl|lineage)\b`)
	for _, tab := range []int{tabList, tabProblems, tabLibrary, tabHome} {
		m.tab = tab
		switch tab {
		case tabProblems:
			m.loadProblems()
		}
		for _, l := range strings.Split(ansi.Strip(m.View()), "\n") {
			if strings.Contains(l, "Archo ID") {
				continue
			}
			if leakRe.MatchString(l) || words.MatchString(l) {
				t.Errorf("tab %d shows a developer term: %q", tab, strings.TrimSpace(l))
			}
		}
	}
}

// 16 §7 rule 8: a TUI row is one line; overflow is cut with … and the hidden count is said
// ("and N more" under the last run's Mods).
func TestRule167W3RowsEllipsizeAndCountTheRest(t *testing.T) {
	m := rule164W2Model(t)
	if got := fit("a name far too long for its column", 12); ansi.StringWidth(got) != 12 || !strings.HasSuffix(got, "…") {
		t.Errorf("fit cut %q", got)
	}
	m.loadProblems()
	mods := make([]view.RunMod, view.RunShown+3)
	for i := range mods {
		mods[i] = view.RunMod{Name: "Mod " + itoa(i), Errors: 1}
	}
	m.prob.run = &view.RunSummary{Errors: len(mods), Mods: mods}
	lines := m.runModLines()
	if len(lines) != view.RunShown+1 {
		t.Fatalf("%d lines for %d Mods, want %d named and one count", len(lines), len(mods), view.RunShown)
	}
	if got := ansi.Strip(lines[len(lines)-1]); !strings.Contains(got, "and 3 more") {
		t.Errorf("the hidden count reads %q", got)
	}
}

// 16 §7 "Icons": the lock icon is not shown (official.order says where Core goes): no TUI
// code draws ic.lock.
func TestRule167W3NoLockIcon(t *testing.T) {
	t.Parallel()
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		fs := token.NewFileSet()
		file, err := parser.ParseFile(fs, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name == "lock" {
				if id, ok := s.X.(*ast.Ident); ok && id.Name == "ic" {
					t.Errorf("%s: draws the lock icon", fs.Position(s.Pos()))
				}
			}
			return true
		})
	}
}
