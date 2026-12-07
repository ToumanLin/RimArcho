package app

import (
	"errors"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/ids"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// 13 §2: an ID prefix stays exact: a prefix shared by a live Instance and a tombstone names
// both (ambiguous), it does not fall back to the live one as pkg:, ws: and L# do.
func TestRule13IDPrefixDoesNotPreferLive(t *testing.T) {
	live := &store.Mod{ID: "abcdlive2222", Status: identity.Live}
	gone := &store.Mod{ID: "abcdgone3333", Status: identity.Tombstone}
	ix := &Index{Mods: []*store.Mod{live, gone}, ByID: map[string]*store.Mod{live.ID: live, gone.ID: gone},
		inst: ids.NewShortener([]string{live.ID, gone.ID})}
	_, err := ix.ResolveOne("abcd")
	var amb *Ambiguous
	if !errors.As(err, &amb) || len(amb.Mods) != 2 {
		t.Fatalf("prefix abcd: %v", err)
	}
}
