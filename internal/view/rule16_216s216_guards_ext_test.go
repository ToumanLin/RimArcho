package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.16 (What RimArcho did): the "problems N" count is of the actions that failed, were
// refused or partly done, or have such a step; an action that went well with no bad step is not
// one.
func TestRule16216OperationsProblemsCount(t *testing.T) {
	e := testkit.New(t)
	e.App.Ops.Add(oplog.Row{Op: oplog.Trash, Subject: "fine"})
	e.App.Ops.Add(oplog.Row{Op: oplog.Trash, Subject: "partly", Result: oplog.Partial})
	h := e.App.Ops.Begin(oplog.Row{Op: oplog.Uninstall, Subject: "with a bad step"})
	h.Child(oplog.Row{Op: oplog.Trash, Subject: "Saves", Result: oplog.Failed})
	h.End(oplog.OK, "")
	p, err := view.Operations(e.App)
	if err != nil {
		t.Fatal(err)
	}
	bad := map[string]bool{}
	for _, r := range p.Rows {
		bad[r.Subject] = r.Bad
	}
	if p.Failed != 2 || bad["fine"] || !bad["partly"] || !bad["with a bad step"] {
		t.Fatalf("problems %d, rows %v", p.Failed, bad)
	}
}
