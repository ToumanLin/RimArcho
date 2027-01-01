//go:build windows || cgo

package gui

import (
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"os/exec"
	"testing"
)

// The frontend behavior suites under testdata (dom.mjs is their shared helper).
// One node process runs them all; node --test still isolates each file.
var frontendNodeSuites = []string{
	"testdata/about.mjs",
	"testdata/accent.mjs",
	"testdata/archo.mjs",
	"testdata/archopat.mjs",
	"testdata/badgepop.mjs",
	"testdata/behind.mjs",
	"testdata/buttontip.mjs",
	"testdata/changenotes.mjs",
	"testdata/command-panel.mjs",
	"testdata/searchfield.mjs",
	"testdata/credit.mjs",
	"testdata/datatables.mjs",
	"testdata/disabledrows.mjs",
	"testdata/foldmotion.mjs",
	"testdata/deps.mjs",
	"testdata/detail-follow.mjs",
	"testdata/editorbadges.mjs",
	"testdata/editorfilter.mjs",
	"testdata/editorlaunch.mjs",
	"testdata/englishone.mjs",
	"testdata/envnotice.mjs",
	"testdata/envswitch.mjs",
	"testdata/exchange.mjs",
	"testdata/feedback.mjs",
	"testdata/guide.mjs",
	"testdata/guideexamples.mjs",
	"testdata/hints.mjs",
	"testdata/imagetext.mjs",
	"testdata/looks.mjs",
	"testdata/home-memory.mjs",
	"testdata/home-launchpress.mjs",
	"testdata/home-reads.mjs",
	"testdata/launchended.mjs",
	"testdata/leftout.mjs",
	"testdata/listgroups.mjs",
	"testdata/relations.mjs",
	"testdata/localundo.mjs",
	"testdata/modtable.mjs",
	"testdata/nativemenu.mjs",
	"testdata/needs.mjs",
	"testdata/nullreplies.mjs",
	"testdata/oneread.mjs",
	"testdata/optins.mjs",
	"testdata/ordercompare.mjs",
	"testdata/outsidechange.mjs",
	"testdata/pagerestore.mjs",
	"testdata/analyzesay.mjs",
	"testdata/firstrun.mjs",
	"testdata/fulldetail.mjs",
	"testdata/fulltitle.mjs",
	"testdata/gamelog.mjs",
	"testdata/gamelog-tools.mjs",
	"testdata/gamelog-order.mjs",
	"testdata/packs.mjs",
	"testdata/perfreports.mjs",
	"testdata/paths.mjs",
	"testdata/planhead.mjs",
	"testdata/playerdata.mjs",
	"testdata/planmanage.mjs",
	"testdata/popups.mjs",
	"testdata/copyswitch.mjs",
	"testdata/press.mjs",
	"testdata/spoiler.mjs",
	"testdata/settingqueued.mjs",
	"testdata/relang.mjs",
	"testdata/resetask.mjs",
	"testdata/rule16_1-enable-dim.mjs",
	"testdata/rule16_7_accent.mjs",
	"testdata/review.mjs",
	"testdata/rule16-211.mjs",
	"testdata/rule16_29wB.mjs",
	"testdata/rule16-29w3r-guards.mjs",
	"testdata/rules.mjs",
	"testdata/saves.mjs",
	"testdata/select.mjs",
	"testdata/separators.mjs",
	"testdata/sortsteps.mjs",
	"testdata/statekeys.mjs",
	"testdata/status-motion.mjs",
	"testdata/subscribe.mjs",
	"testdata/subscriptions.mjs",
	"testdata/tagrows.mjs",
	"testdata/tasks.mjs",
	"testdata/textures.mjs",
	"testdata/uizoom.mjs",
	"testdata/usageguide.mjs",
	"testdata/verdictagain.mjs",
	"testdata/votes.mjs",
	"testdata/weakrules.mjs",
	"testdata/window-chrome.mjs",
}

func TestFrontendNodeSuites(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	// The quiet reporter prints only the failing tests, not every passing one with them.
	args := append([]string{"--experimental-vm-modules", "--test", "--test-reporter=../../../scripts/quiet-reporter.mjs"}, frontendNodeSuites...)
	if out, err := hide.Cmd(exec.Command(node, args...)).CombinedOutput(); err != nil {
		t.Fatalf("frontend suites: %v\n%s", err, out)
	}
}
