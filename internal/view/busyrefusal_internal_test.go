package view

import (
	"errors"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A refusal because the database is busy is said in plain words, never SQLite's (16 §6).
func TestBusyRefusalWords(t *testing.T) {
	e := testkit.New(t)
	o := refused(e.App, &Outcome{What: ListSort}, errors.New("save workspace: database is locked (5) (SQLITE_BUSY)"))
	if !o.Busy || strings.Contains(o.Text, "SQLITE") || strings.Contains(o.Text, "locked") || len(o.Refused) != 1 {
		t.Fatalf("%+v", o)
	}
	o = refused(e.App, &Outcome{What: ListSort}, errors.New("no list"))
	if o.Busy {
		t.Fatal("another refusal is not busy")
	}
}
