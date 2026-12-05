package app

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/modsec"
)

// Every security code is "security." and a rule the scan rates, and every rule has a code.
func TestSecurityCodesAreRules(t *testing.T) {
	rules := map[string]bool{}
	for _, r := range []string{modsec.RuleKnownBad, modsec.RuleDownloadRun, modsec.RuleDataTheft, modsec.RuleExfil, modsec.RuleInjection,
		modsec.RulePersistence, modsec.RuleFakeLetter, modsec.RulePrograms, modsec.RuleCopy, modsec.RuleChain, modsec.RuleMemoryRun, modsec.RuleNetwork} {
		rules[r] = true
	}
	if len(SecurityCodes) != len(rules) {
		t.Fatalf("%d codes for %d rules", len(SecurityCodes), len(rules))
	}
	for _, c := range SecurityCodes {
		if !rules[strings.TrimPrefix(c, "security.")] {
			t.Errorf("%s is not a rule", c)
		}
	}
}
