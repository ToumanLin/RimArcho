package archlint

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// A behaviour change updates the test that guards it in the same commit (AGENTS.md, Changing
// code). Each commit on the branch (from the merge base of HEAD and master, merges left out)
// that changes shipped code (a .go, .js or .css file under cmd/ or internal/ that is not a
// test) also touches a test (a _test.go file, a testdata/ folder, a *.test.mjs file) or a
// docs/specs/ line, or its message has the trailer "Tests: none (reason)" for what no test can
// check (looks, a refactor with no behaviour change). Changes that are only layout (gofmt),
// only comments, code moved from one place to another, or whole declarations deleted pass
// without the trailer. Unlike the CHANGELOG and VM-test records (one per branch), this is per
// commit: the test belongs with the change. Uncommitted work is not checked: the trailer can
// only be written when committing.

var (
	testCode    = regexp.MustCompile(`_test\.go$|\.test\.mjs$|(^|/)testdata/|^docs/specs/`)
	testedCode  = regexp.MustCompile(`^(cmd|internal)/.*\.(go|js|css)$`)
	waiveTests  = regexp.MustCompile(`(?mi)^tests:\s*none\s*\(\s*\S`)
	importSpec  = regexp.MustCompile(`^(\w+\s+|\.\s+|_\s+)?"[^"]+"$`)
	lineComment = regexp.MustCompile(`(^|\s)//.*$`)
	inlineBlock = regexp.MustCompile(`/\*.*?\*/`)
	allSpace    = regexp.MustCompile(`\s+`)
)

// branchCommit is a commit's message, the files it touches and its patch (-U0) of shipped code.
type branchCommit struct {
	sha, message string
	files        []string
	hunks        []diffHunk
}

// diffHunk is one -U0 hunk: the lines it removes and the lines it adds, without "-" / "+".
type diffHunk struct {
	file     string
	del, add []string
}

// testsProblems: one per commit that changes shipped code's behaviour with no test, no
// specification line and no "Tests: none" trailer.
func testsProblems(commits []branchCommit) []string {
	var out []string
	for _, c := range commits {
		code, tested := "", false
		for _, p := range c.files {
			if testCode.MatchString(p) {
				tested = true
			} else if code == "" && testedCode.MatchString(p) && !notShipped.MatchString(p) {
				code = p
			}
		}
		if code == "" || tested || waiveTests.MatchString(c.message) {
			continue
		}
		at := behaviourChange(c.hunks)
		if at == "" {
			continue
		}
		subject, _, _ := strings.Cut(strings.TrimSpace(c.message), "\n")
		out = append(out, fmt.Sprintf("AGENTS.md (Changing code): commit %.8s %q changes shipped code (%s) but no test: add or update the test that guards the change (a _test.go file, testdata/ or a *.test.mjs file, its rule in the doc comment) in the same commit, or a docs/specs/ line when no test can hold it; for a change no test can check (looks, a refactor with no behaviour change) put the trailer \"Tests: none (reason)\" in the commit's message", c.sha, subject, at))
	}
	return out
}

// behaviourChange is the first file whose change is more than layout, comments, code moved
// within the commit or whole declarations deleted; "" when there is none.
func behaviourChange(hunks []diffHunk) string {
	// a hunk whose code reads the same without white space is layout (a line split or
	// joined); a removed line an added one has again (gofmt's alignment, a move): neither counts
	removed := map[string][]*bool{}
	used := make([][]bool, len(hunks))
	layout := make([]bool, len(hunks))
	for i, h := range hunks {
		used[i] = make([]bool, len(h.del))
		if layout[i] = joinedKey(h.del) == joinedKey(h.add); layout[i] {
			continue
		}
		for j, l := range h.del {
			if k := codeKey(l); k != "" {
				removed[k] = append(removed[k], &used[i][j])
			}
		}
	}
	changed := ""
	for i, h := range hunks {
		if layout[i] {
			continue
		}
		for _, l := range codeLines(h.add) {
			k := codeKey(l)
			if left := removed[k]; len(left) > 0 {
				*left[0] = true
				removed[k] = left[1:]
				continue
			}
			if changed == "" {
				changed = h.file
			}
		}
	}
	if changed != "" {
		return changed
	}
	// what is left removed: whole declarations (from the left margin, braces balanced) and
	// imports pass; a statement taken out of a body does not
	for i, h := range hunks {
		if layout[i] {
			continue
		}
		var left []string
		for j, l := range h.del {
			if !used[i][j] {
				left = append(left, l)
			}
		}
		if !wholeDeclarations(codeLines(left)) {
			return h.file
		}
	}
	return ""
}

// joinedKey is the lines' code without comments and white space, as one string.
func joinedKey(lines []string) string {
	var b strings.Builder
	for _, l := range codeLines(lines) {
		b.WriteString(codeKey(l))
	}
	return b.String()
}

// codeLines drops blank lines and comments (a /* */ block over several lines included).
func codeLines(lines []string) []string {
	var out []string
	inBlock := false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if inBlock {
			if _, after, ok := strings.Cut(t, "*/"); ok {
				inBlock = false
				t = strings.TrimSpace(after)
			} else {
				continue
			}
		}
		if strings.HasPrefix(t, "/*") && !strings.Contains(t[2:], "*/") {
			inBlock = true
			continue
		}
		if codeKey(t) != "" {
			out = append(out, l)
		}
	}
	return out
}

// codeKey is a line without its comments and white space ("" for a comment or a blank line).
func codeKey(l string) string {
	l = inlineBlock.ReplaceAllString(l, "")
	l = lineComment.ReplaceAllString(l, "")
	if t := strings.TrimSpace(l); t == "*" || strings.HasPrefix(t, "* ") || t == "*/" {
		return "" // the inside of a /* */ block
	}
	return allSpace.ReplaceAllString(l, "")
}

// wholeDeclarations: lines that start at the left margin and close every brace they open,
// or imports.
func wholeDeclarations(lines []string) bool {
	depth := 0
	for i, l := range lines {
		if importSpec.MatchString(strings.TrimSpace(l)) && depth == 0 {
			continue
		}
		if depth == 0 && (l == "" || l[0] == ' ' || l[0] == '\t') {
			return false
		}
		depth += strings.Count(l, "{") + strings.Count(l, "(") - strings.Count(l, "}") - strings.Count(l, ")")
		if depth < 0 || i == len(lines)-1 && depth != 0 {
			return false
		}
	}
	return true
}

// branchCommits reads the commits of revs (as for git log) with their -U0 patches.
func branchCommits(root, revs string) ([]branchCommit, bool) {
	out, ok := gitOut(root, "log", "--no-merges", "-U0", "--no-color", "--no-ext-diff", "--format=%x00%H%x00%B%x00", revs)
	if !ok {
		return nil, false
	}
	return parseCommits(out), true
}

// parseCommits reads git log's output with the format "%x00%H%x00%B%x00" and -U0 patches.
func parseCommits(out string) []branchCommit {
	var commits []branchCommit
	parts := strings.Split(out, "\x00")
	for i := 1; i+2 < len(parts); i += 3 {
		c := branchCommit{sha: strings.TrimSpace(parts[i]), message: parts[i+1]}
		var h *diffHunk
		file, inHunk := "", false
		for _, l := range strings.Split(strings.ReplaceAll(parts[i+2], "\r\n", "\n"), "\n") {
			switch {
			case strings.HasPrefix(l, "diff --git "):
				_, b, _ := strings.Cut(l, " b/")
				file, inHunk, h = b, false, nil
				c.files = append(c.files, file)
			case strings.HasPrefix(l, "@@"):
				inHunk = true
				if testedCode.MatchString(file) && !notShipped.MatchString(file) {
					c.hunks = append(c.hunks, diffHunk{file: file})
					h = &c.hunks[len(c.hunks)-1]
				} else {
					h = nil
				}
			case !inHunk || h == nil:
			case strings.HasPrefix(l, "-"):
				h.del = append(h.del, l[1:])
			case strings.HasPrefix(l, "+"):
				h.add = append(h.add, l[1:])
			}
		}
		commits = append(commits, c)
	}
	return commits
}

func TestArchBranchTests(t *testing.T) {
	t.Parallel()
	root, _ := repoRoot(t)
	base, ok := gitOut(root, "merge-base", "HEAD", "refs/heads/master")
	if !ok || base == "" {
		t.Skip("no git or no local master branch: nothing to compare with")
	}
	commits, ok := branchCommits(root, base+"..HEAD")
	if !ok {
		t.Skip("git log failed")
	}
	report(t, testsProblems(commits))
}

func TestArchBranchTestsDetection(t *testing.T) {
	t.Parallel()
	hunk := func(file string, del, add string) diffHunk {
		var h diffHunk
		h.file = file
		if del != "" {
			h.del = strings.Split(del, "\n")
		}
		if add != "" {
			h.add = strings.Split(add, "\n")
		}
		return h
	}
	code := hunk("internal/app/plan.go", "\treturn a", "\treturn b")
	for _, tc := range []struct {
		name string
		c    branchCommit
		want int
	}{
		{"code, no test", branchCommit{files: []string{"internal/app/plan.go"}, hunks: []diffHunk{code}}, 1},
		{"code and its test", branchCommit{files: []string{"internal/app/plan.go", "internal/app/plan_test.go"}, hunks: []diffHunk{code}}, 0},
		{"code and a frontend suite", branchCommit{files: []string{"internal/surface/gui/assets/js/main.js", "internal/surface/gui/testdata/a.mjs"},
			hunks: []diffHunk{hunk("internal/surface/gui/assets/js/main.js", "  x = 1;", "  x = 2;")}}, 0},
		{"code and a node test", branchCommit{files: []string{"internal/app/plan.go", "scripts/vm/x.test.mjs"}, hunks: []diffHunk{code}}, 0},
		{"code and a spec line", branchCommit{files: []string{"internal/app/plan.go", "docs/specs/07-plans.md"}, hunks: []diffHunk{code}}, 0},
		{"waived", branchCommit{message: "Look\n\nTests: none (looks only)\n", files: []string{"internal/app/plan.go"}, hunks: []diffHunk{code}}, 0},
		{"waiver without a reason", branchCommit{message: "Look\n\nTests: none\n", files: []string{"internal/app/plan.go"}, hunks: []diffHunk{code}}, 1},
		{"css", branchCommit{files: []string{"internal/surface/gui/assets/app.css"},
			hunks: []diffHunk{hunk("internal/surface/gui/assets/app.css", "  gap: 4px;", "  gap: 6px;")}}, 1},
		{"not shipped", branchCommit{files: []string{"internal/testkit/k.go", "scripts/x.mjs", "docs/a.md"}}, 0},
		{"gofmt", branchCommit{files: []string{"internal/app/plan.go"},
			hunks: []diffHunk{hunk("internal/app/plan.go", "\ta  = 1\n\tbb = 2", "\ta = 1\n\tbb    = 2")}}, 0},
		{"gofmt splits a line", branchCommit{files: []string{"internal/env/detect.go"},
			hunks: []diffHunk{hunk("internal/env/detect.go", "\tsort.Slice(out, func(i, j int) bool { return a(i) > a(j) })", "\tsort.Slice(out, func(i, j int) bool {\n\t\treturn a(i) > a(j)\n\t})")}}, 0},
		{"comments", branchCommit{files: []string{"internal/app/plan.go"},
			hunks: []diffHunk{hunk("internal/app/plan.go", "\t// old\n\tx := 1 // why", "\t// new, longer\n\t/* more\n\tlines */\n\tx := 1 // why not")}}, 0},
		{"js block comment", branchCommit{files: []string{"internal/surface/gui/assets/js/a.js"},
			hunks: []diffHunk{hunk("internal/surface/gui/assets/js/a.js", "", "/**\n * a note\n */")}}, 0},
		{"moved between files", branchCommit{files: []string{"internal/app/a.go", "internal/app/b.go"},
			hunks: []diffHunk{hunk("internal/app/a.go", "func f() {\n\treturn\n}", ""), hunk("internal/app/b.go", "", "func f() {\n\treturn\n}")}}, 0},
		{"dead function deleted", branchCommit{files: []string{"internal/app/plan.go"},
			hunks: []diffHunk{hunk("internal/app/plan.go", "// f does x\nfunc f() {\n\treturn\n}\n", ""), hunk("internal/app/plan.go", "\t\"strings\"", "")}}, 0},
		{"statement deleted", branchCommit{files: []string{"internal/surface/gui/assets/js/main.js"},
			hunks: []diffHunk{hunk("internal/surface/gui/assets/js/main.js", "    verdictNote = null;", "")}}, 1},
		{"line added", branchCommit{files: []string{"internal/surface/gui/linklifecycle.go"},
			hunks: []diffHunk{hunk("internal/surface/gui/linklifecycle.go", "", "\tlines = append(lines, x)")}}, 1},
	} {
		expect(t, tc.name, testsProblems([]branchCommit{tc.c}), tc.want)
	}
	// git log's output: a "+++" line inside a hunk is an added "++" line, not a header
	log := "\x00abc\x00Subject\n\x00\ndiff --git a/internal/app/x.js b/internal/app/x.js\n--- a/internal/app/x.js\n+++ b/internal/app/x.js\n@@ -1 +1 @@\n-i++\n+++i\n"
	cs := parseCommits(log)
	if len(cs) != 1 || len(cs[0].hunks) != 1 || cs[0].hunks[0].del[0] != "i++" || cs[0].hunks[0].add[0] != "++i" || cs[0].files[0] != "internal/app/x.js" {
		t.Fatalf("parseCommits: %+v", cs)
	}
}
