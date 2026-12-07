package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func rule13w3aFind(rows []oplog.Row, op string) *oplog.Row {
	for i := range rows {
		if rows[i].Op == op {
			return &rows[i]
		}
	}
	return nil
}

// 13 §1.3: backing up saves writes a save.backup row and recycling saves a save.trash row.
func TestRule13SaveBackupAndTrashRows(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	e.App.TrashFunc = os.Remove
	s := rule12s4Find(t, e, "Tundra")
	if r, err := e.App.BackupSaves([]*app.Save{s}, true, ""); err != nil || !r.Done {
		t.Fatalf("backup %+v %v", r, err)
	}
	p, err := e.App.TrashSaves([]*app.Save{rule12s4Find(t, e, "Tundra 2")}, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.TrashSaves([]*app.Save{rule12s4Find(t, e, "Tundra 2")}, true, p.Token); err != nil {
		t.Fatal(err)
	}
	rows := opRows(t, e)
	b, tr := rule13w3aFind(rows, oplog.SaveBackup), rule13w3aFind(rows, oplog.SaveTrash)
	if b == nil || b.Result != oplog.OK || tr == nil || tr.Result != oplog.OK {
		t.Fatalf("rows %+v", rows)
	}
}

// 13 §1.3: a launch is a parent row, and the links it creates are a link.create step of it.
func TestRule13LaunchLinksAreSteps(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	e.WriteMod(filepath.Join(e.SteamCMD, "4100"), testkit.Sample("tester.linked", "Linked"))
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("enable", "pkg:tester.linked")
	e.MustRun("launch")
	rows := opRows(t, e)
	l, c := findOp(rows, oplog.Launch, oplog.OK), rule13w3aFind(rows, oplog.LinkCreate)
	if l == nil || c == nil || c.Batch != l.ID {
		t.Fatalf("rows %+v", rows)
	}
}

// 13 §1.3: a credit handoff's rewrite of ModsConfig.xml is a modsconfig.write row whose
// detail names the credit handoff.
func TestRule13CreditHandoffWritesModsConfigRow(t *testing.T) {
	t.Parallel()
	e, batch, items := creditEnv(t, "8100")
	e.App.TrashFunc = func(path string) error { return creditRecycle(e, path) }
	creditStart(t, e, batch, items)
	creditClient(t, e, items)
	e.MustRun("enable", items[0].InstanceID)
	e.MustRun("save")
	e.MustRun("scan")
	old := mustCreditMod(t, e, items[0].InstanceID)
	target := refID(t, e, "Credit 8100", source.Workshop)
	en, _ := e.App.Env()
	if err := e.App.Store.AddCreditDeployment(items[0], en.ID, e.App.Store.CurrentPlanID(en.ID)); err != nil {
		t.Fatal(err)
	}
	it := items[0]
	it.State, it.TargetID = "switching", target
	if err := e.App.Store.SaveCreditItem(it); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.Swap(old.ID, target); err != nil {
		t.Fatal(err)
	}
	r, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.CreditStep(nil); err != nil {
		t.Fatal(err)
	}
	rows, err := e.App.Operations(oplog.Query{Op: oplog.ModsConfigWrite})
	if err != nil || len(rows) == 0 || !strings.HasSuffix(rows[0].Detail, "credit handoff") {
		t.Fatalf("rows %+v %v", rows, err)
	}
}

// 13 §1.3: applying a look writes a looks.choice row naming the look and the plan.
func TestRule13LooksApplyWritesChoiceRow(t *testing.T) {
	t.Parallel()
	e := looksEnv(t)
	applyLook(t, e, gunLook, "pkg:looks.a", app.LooksPlan)
	rows, err := e.App.Operations(oplog.Query{Op: oplog.LooksChoice})
	if err != nil || len(rows) != 1 || rows[0].Subject != gunLook || !strings.HasPrefix(rows[0].Target, "plan:") || !strings.HasPrefix(rows[0].Detail, "apply from ") {
		t.Fatalf("looks.choice rows %+v %v", rows, err)
	}
}

// 13 §1.3: a new program that does not start is put back and recorded as an
// update.rollback row.
func TestRule13SelfUpdateRollbackRow(t *testing.T) {
	if !app.SelfUpdateSupported() {
		t.Skip("program replacement is Windows-only")
	}
	t.Parallel()
	ctx := context.Background()
	e := testkit.New(t)
	f := newSelfRelease(t)
	f.use(e.App)
	if _, err := e.App.RunAutomatic(ctx, "self", nil); err != nil {
		t.Fatal(err)
	}
	e.App.SelfVersionOf = func(context.Context, string) (string, error) { return "", errors.New("exit status 3") }
	if _, err := e.App.InstallSelfUpdate(ctx, nil); err == nil {
		t.Fatal("a program that does not start was installed")
	}
	rows, err := e.App.Ops.Recent(oplog.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if r := rule13w3aFind(rows, oplog.UpdateRollback); r == nil || r.Result != oplog.OK {
		t.Fatalf("rows %+v", rows)
	}
}
