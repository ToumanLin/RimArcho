package app_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// word makes a distinct name of letters (digits would be folded into one template).
func word(i int) string {
	return string(rune('A'+i/26)) + string(rune('a'+i%26)) + "x"
}

// A test run lists at most 30 error clusters; an exception after 30 warnings is one of
// them, never folded away as "1 more" (VM round 1.1.9 V2 bug 6, 20 §2).
func TestTestRunListsExceptionsFirst(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	var sb strings.Builder
	for i := range 29 {
		fmt.Fprintf(&sb, "[Compat] Patch operation Verse.PatchOperationAdd(Defs/ThingDef[defName=\"%s\"]/comps) failed\nfile: C:/Mods/Compat%s/Patches/p.xml\n\n", word(i), word(i))
	}
	sb.WriteString("Could not load Texture2D at 'Things/Item/Gizmo' in any active mod or in base resources.\n\n")
	sb.WriteString("Exception ticking Pawn7: System.NullReferenceException: Object reference not set to an instance of an object\n  at Foo.Bar.Tick () [0x0] in <0>:0\n\n")
	e.App.TestGameStart = fakeTestGame(t, "menu", sb.String())
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 5 * time.Second, Settle: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if r.ClustersTotal <= 30 {
		t.Fatalf("the fixture makes %d clusters, want more than 30", r.ClustersTotal)
	}
	if len(r.Clusters) != 30 {
		t.Fatalf("%d listed", len(r.Clusters))
	}
	found := false
	for _, c := range r.Clusters {
		found = found || c.Class == "exception"
		if c.Class == "texture-missing" {
			t.Fatalf("a missing texture listed before an exception: %+v", c)
		}
	}
	if !found {
		t.Fatalf("the exception is not listed: %d clusters", r.ClustersTotal)
	}
	if b, err := os.ReadFile(filepath.Join(r.RunDir, "report.json")); err != nil || !strings.Contains(string(b), "NullReferenceException") {
		t.Fatalf("report.json lost it: %v", err)
	}
}
