package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
)

// rule05NoMatch is a patch.no-match problem of instance x with the given reasons.
func rule05NoMatch(reasons ...string) *app.Problem {
	f := &finding.Finding{Code: "patch.no-match", Severity: finding.Warning, Subjects: []string{finding.Inst("x")},
		Claim: "Patches/A.xml:3 PatchOperationAdd ThingDef[defName=\"Gun_A\"] matched nothing"}
	for _, r := range reasons {
		f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Inferred, Text: "reason " + r})
	}
	return &app.Problem{Finding: f, Ref: "p:1"}
}

// 05 §4.4 "Player-facing use by reason": a patch whose target no installed Mod defines
// (target-missing) is a quiet, uncounted hint that calls it harmless, even when the last log
// shows the red error; a patch outdated for its target (stale-name) the log shows failing is a
// counted warning.
func TestRule05TargetMissingStaysQuiet(t *testing.T) {
	t.Parallel()
	logged := []*app.Problem{{Finding: &finding.Finding{Code: "log.patch-failed"}}}
	for _, c := range []struct {
		reason string
		logs   []*app.Problem
		warn   bool
		why    string
	}{
		{analyze.ReasonTargetMissing, nil, false, "a Mod that is not installed"},
		{analyze.ReasonTargetMissing, logged, false, "the red error in the last run is this"},
		{analyze.ReasonStaleName, logged, true, "it failed in the last run"},
	} {
		n := patchItem(nil, finding.Inst("x"), "X", []*app.Problem{rule05NoMatch(c.reason)}, c.logs)
		if n.Counted != c.warn || (n.Status == StatusWarn) != c.warn || !strings.Contains(n.Why, c.why) {
			t.Errorf("%s (logged %v): counted %v status %v why %q", c.reason, c.logs != nil, n.Counted, n.Status, n.Why)
		}
	}
}
