package app_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule162161FATaskFileRereadWithinTwoSeconds: Q04 a task file written within the last 2 s is
// read again even when its time stamp and size look unchanged (16 §2.16.1).
func TestRule162161FATaskFileRereadWithinTwoSeconds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.json")
	writer, reader := app.OpenTasks(path), app.OpenTasks(path)
	id := writer.Begin("test", "rule162161fa-1", nil)
	writer.Finish(id, app.TaskDone, "")
	rule162161faObjs := func() []string {
		var objs []string
		for _, task := range reader.List() {
			objs = append(objs, task.Obj)
		}
		return objs
	}
	if got := rule162161faObjs(); !slices.Contains(got, "rule162161fa-1") {
		t.Fatalf("the other window's record is not read: %v", got)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// another write within the clock's tick: same size, same modification time
	if err := os.WriteFile(path, bytes.ReplaceAll(b, []byte("rule162161fa-1"), []byte("rule162161fa-2")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got := rule162161faObjs(); !slices.Contains(got, "rule162161fa-2") {
		t.Fatalf("a write within 2 s with an unchanged stamp is not read again: %v", got)
	}
}

// TestRule162161FAAtMostFiveFacts: A18 shared Mod facts send at most 5 facts a day (16 §2.16.1).
func TestRule162161FAAtMostFiveFacts(t *testing.T) {
	e := setup(t, false)
	for i := range 8 {
		e.AddWorkshop(fmt.Sprint(4000+i), testkit.Sample(fmt.Sprintf("tester.rule162161fa%d", i), "More"))
	}
	scanNow(t, e)
	if all := e.App.ShareableFacts(100); len(all) < 8 {
		t.Fatalf("fixture has %d facts, want 8 or more", len(all))
	}
	if up := e.App.BuildFacts(); len(up.Facts) != 5 {
		t.Fatalf("one day's upload carries %d facts, want 5", len(up.Facts))
	}
}
