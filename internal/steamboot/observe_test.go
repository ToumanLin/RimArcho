package steamboot

import (
	"slices"
	"sync"
	"testing"
)

// TestRule17SteamPeerRotation: 17 §2.2. A failed Steam CDN peer is
// deprioritized for just this package. Keep the same bounded fallback set.
func TestRule17SteamPeerRotation(t *testing.T) {
	s := source{hosts: []string{"a", "b", "c", "d", "e", "f"}, failed: &sync.Map{}}
	s.failed.Store("a", true)
	s.failed.Store("c", true)
	if !slices.Equal(s.candidates(0), []string{"b", "d", "e", "a", "c"}) || !slices.Equal(s.candidates(3), []string{"d", "e", "f", "b", "a"}) {
		t.Fatal("bad peer order")
	}
	next := source{hosts: s.hosts, failed: &sync.Map{}}
	if next.candidates(0)[0] != "a" {
		t.Fatal("leaked state")
	}
	for _, h := range s.hosts {
		s.failed.Store(h, true)
	}
	if !slices.Equal(s.candidates(0), s.hosts[:5]) {
		t.Fatal("missing fallback")
	}
	if !localCDN("st.dl.eccdnx.com") || localCDN("st.dl.eccdnx.com.invalid") {
		t.Fatal("bad class")
	}
}
