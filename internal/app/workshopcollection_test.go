package app

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestRule11CollectionReceipts: creation is never retried and an uncertain
// second step keeps the new private collection link (11 §1).
func TestRule11CollectionReceipts(t *testing.T) {
	for _, mode := range []string{"complete", "partial", "wrong", "unchanged", "missing"} {
		calls := 0
		action := "create"
		ids := []string{"99"}
		if mode == "unchanged" {
			action = "add"
			ids = []string{"18", "99"}
		}
		run := func(_ context.Context, _, _ string, _ []string, op string, _ uint64, _ string, emit func(connectorEvent)) error {
			calls++
			if op != "collection-"+action {
				t.Fatal(op)
			}
			if mode == "missing" {
				return nil
			}
			if mode == "unchanged" {
				emit(connectorEvent{Stage: "unchanged", ID: 18})
				return nil
			}
			emit(connectorEvent{Stage: "created", ID: 18})
			if mode == "partial" {
				return errors.New("interrupted")
			}
			id := uint64(18)
			if mode == "wrong" {
				id++
			}
			emit(connectorEvent{Stage: "changed", ID: id})
			return nil
		}
		url, changed, err := runCollectionChange(context.Background(), run, "", "", action, ids, "example")
		if calls != 1 || changed != (mode == "complete") || (err == nil) != (mode == "complete" || mode == "unchanged") {
			t.Fatal(mode, url, changed, err)
		}
		if mode != "missing" && !strings.HasSuffix(url, "id=18") {
			t.Fatal(url)
		}
		if mode == "partial" && !strings.Contains(err.Error(), url) {
			t.Fatal(err)
		}
	}
}

// TestRule11CollectionInputs: require a child distinct from the collection,
// a bounded title, and an explicit known operation (11 §1).
func TestRule11CollectionInputs(t *testing.T) {
	for _, args := range [][3]string{{"delete", "1", "2"}, {"create", " ", "2"}, {"create", strings.Repeat("a", 101), "3"}, {"add", "1", "1"}, {"remove", "2", "0"}} {
		if _, _, err := collectionRequest(args[0], args[1], args[2]); err == nil {
			t.Fatal(args)
		}
	}
	ids, title, err := collectionRequest("create", " My Mods ", "ws:42")
	if err != nil || title != "My Mods" || len(ids) != 1 || ids[0] != "42" {
		t.Fatal(ids, title, err)
	}
}
