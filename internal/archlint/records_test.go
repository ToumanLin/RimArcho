package archlint

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// A branch that changes what ships also records it (17 §5): CHANGELOG.md for any shipped
// code, and a row in UserGuide/release-vm-tests/ for code a player sees (a new or changed
// feature, key or dialog). The check compares the working tree with the merge base of HEAD
// and master, so it runs on a feature branch or uncommitted work and is silent on master
// itself and in CI checkouts without a local master. A commit on the branch whose message
// has the trailer "Changelog: none" or "VM-tests: none" (with a reason) waives that record.

var (
	shippedCode = regexp.MustCompile(`^(cmd|internal|monitor)/`)
	notShipped  = regexp.MustCompile(`_test\.go$|_test\.mjs$|\.test\.mjs$|(^|/)testdata/|^internal/(testkit|archlint|speccheck)/`)
	playerSeen  = regexp.MustCompile(`^(cmd/|internal/(surface|view)/|internal/l10ndata/locale/|monitor/)`)
	waiveLog    = regexp.MustCompile(`(?mi)^changelog:\s*none\b`)
	waiveVM     = regexp.MustCompile(`(?mi)^vm-tests:\s*none\b`)
)

// recordProblems: changed are slash paths changed since the merge base; messages are the
// branch's commit messages.
func recordProblems(changed []string, messages string) []string {
	var code, seen string
	changelog, vmRow := false, false
	for _, p := range changed {
		switch {
		case p == "CHANGELOG.md":
			changelog = true
		case strings.HasPrefix(p, "UserGuide/release-vm-tests/"):
			vmRow = true
		case shippedCode.MatchString(p) && !notShipped.MatchString(p):
			if code == "" {
				code = p
			}
			if seen == "" && playerSeen.MatchString(p) {
				seen = p
			}
		}
	}
	var out []string
	if code != "" && !changelog && !waiveLog.MatchString(messages) {
		out = append(out, "17 §5: this branch changes shipped code ("+code+") but not CHANGELOG.md: add an entry under \"## Unreleased\" for what players or CLI / MCP users notice, or commit with the trailer \"Changelog: none (reason)\"")
	}
	if seen != "" && !vmRow && !waiveVM.MatchString(messages) {
		out = append(out, "17 §5: this branch changes code a player sees ("+seen+") but no UserGuide/release-vm-tests/<run>.md: add a row for each new or changed feature, key or dialog in the run file of the session whose setup tests it (UserGuide/release-vm-tests.md says how), or commit with the trailer \"VM-tests: none (reason)\"")
	}
	return out
}

func gitOut(root string, args ...string) (string, bool) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	b, err := hide.Cmd(cmd).Output()
	return strings.TrimSpace(string(b)), err == nil
}

func TestArchBranchRecords(t *testing.T) {
	t.Parallel()
	root, _ := repoRoot(t)
	base, ok := gitOut(root, "merge-base", "HEAD", "refs/heads/master")
	if !ok || base == "" {
		t.Skip("no git or no local master branch: nothing to compare with")
	}
	diff, ok := gitOut(root, "diff", "--name-only", base)
	if !ok {
		t.Skip("git diff failed")
	}
	untracked, _ := gitOut(root, "ls-files", "--others", "--exclude-standard")
	messages, _ := gitOut(root, "log", "--format=%B", base+"..HEAD")
	var changed []string
	for _, p := range strings.Split(diff+"\n"+untracked, "\n") {
		if p = strings.TrimSpace(p); p != "" && !strings.HasPrefix(p, "tmp/") {
			changed = append(changed, p)
		}
	}
	report(t, recordProblems(changed, messages))
}

func TestArchBranchRecordsDetection(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		changed  []string
		messages string
		want     int
	}{
		{"nothing", nil, "", 0},
		{"docs only", []string{"docs/specs/07-plans.md", "AGENTS.md"}, "", 0},
		{"tests only", []string{"internal/app/x_test.go", "internal/app/testdata/a.txt", "internal/testkit/k.go"}, "", 0},
		{"core code, no changelog", []string{"internal/app/plan.go"}, "", 1},
		{"core code, changelog", []string{"internal/app/plan.go", "CHANGELOG.md"}, "", 0},
		{"core code, waived", []string{"internal/app/plan.go"}, "Refactor\n\nChangelog: none (no behaviour change)\n", 0},
		{"view code, no records", []string{"internal/view/bar.go"}, "", 2},
		{"view code, both", []string{"internal/view/bar.go", "CHANGELOG.md", "UserGuide/release-vm-tests/v1-real-home.md"}, "", 0},
		{"locale, vm waived", []string{"internal/l10ndata/locale/en.toml", "CHANGELOG.md"}, "Typo\n\nVM-tests: none (wording)\n", 0},
		{"gui asset", []string{"internal/surface/gui/assets/app.css", "CHANGELOG.md"}, "", 1},
	} {
		expect(t, tc.name, recordProblems(tc.changed, tc.messages), tc.want)
	}
}
