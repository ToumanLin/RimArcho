package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.9: the scan status is one sentence counting the changes by kind, updates first
// (12 Mods updated, 1 packageId changed).
func TestRule1629WBScanStatusSentence(t *testing.T) {
	got := view.ChangeSummary(map[string]int{identity.EvPackageIDChanged: 1, identity.EvUpdated: 12})
	if want := "12 mods updated  1 changed their package id"; got != want {
		t.Fatalf("scan status %q, want %q", got, want)
	}
}

// 16 §2.9: on All mods, Remove subscription takes Delete's place and its key (Del, like delete).
func TestRule1629WBSubscriptionRemoveKeyIsDel(t *testing.T) {
	if got, want := view.OpOf(view.OpSubRemove).Key, view.OpOf(view.OpDelete).Key; got != want || want != "Del" {
		t.Fatalf("remove subscription key %q, delete key %q; want both Del", got, want)
	}
}
