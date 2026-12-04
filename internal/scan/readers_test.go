package scan

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// 04 §1.6: a background scan reads at most Options.Readers Mod folders at once across all
// sources, however many workers each source would get.
func TestCollectReadersCapAcrossSources(t *testing.T) {
	root := t.TempDir()
	var srcs []*source.Source
	for si := range 3 {
		dir := filepath.Join(root, fmt.Sprintf("src%d", si))
		for m := range 8 {
			about := filepath.Join(dir, fmt.Sprintf("mod%d", m), "About")
			if err := os.MkdirAll(about, 0o755); err != nil {
				t.Fatal(err)
			}
			xml := fmt.Sprintf("<ModMetaData><name>M%d%d</name><packageId>t.m%d%d</packageId></ModMetaData>", si, m, si, m)
			if err := os.WriteFile(filepath.Join(about, "About.xml"), []byte(xml), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		srcs = append(srcs, &source.Source{ID: fmt.Sprintf("s%d", si), Kind: source.Local, Label: fmt.Sprintf("s%d", si), Root: dir})
	}
	peak := func(readers int) int {
		var mu sync.Mutex
		now, most := 0, 0
		o := Options{Workers: 4, Readers: readers, Generated: func(string) map[string]bool {
			// called once per Mod folder while it is read
			mu.Lock()
			now++
			most = max(most, now)
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
			mu.Lock()
			now--
			mu.Unlock()
			return nil
		}}
		obs, _ := Collect(srcs, o)
		if len(obs) != 24 {
			t.Fatalf("readers %d: %d observations, want 24", readers, len(obs))
		}
		return most
	}
	if got := peak(2); got > 2 {
		t.Errorf("Readers 2: %d folders read at once", got)
	}
	if got := peak(0); got <= 4 {
		t.Errorf("no cap: at most %d folders at once; three sources of four workers should overlap", got)
	}
}
