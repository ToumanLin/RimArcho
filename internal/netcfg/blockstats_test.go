package netcfg

import (
	"testing"
	"time"
)

// TestRule17BlockBands: 17 §2.2 reports only bounded verified counts and speed bands.
func TestRule17BlockBands(t *testing.T) {
	var b BlockStats
	b.Add(BlockStats{Local: 1, Bytes: 1 << 20})
	b.Add(BlockStats{Miss: 1, HTTPS: 1, Recovered: 1, Bytes: 1 << 20})
	b.Add(BlockStats{Local: -1})
	if b.Bands(time.Second) != "1/1/1/1/3" || b.Bands(0) != "1/1/1/1/na" {
		t.Fatal(b)
	}
	for _, s := range []string{"0/0/0/0/na", "1/0/1/1/na", "0/1/0/1/2", "01/1/1/0/0", "0/0/1/0/2", "1000001/0/0/0/1", "1/0/0/0/9"} {
		if ValidBlockBands(s) {
			t.Error(s)
		}
	}
	if !ValidBlockBands("0/0/1/0/na") || !ValidBlockBands(b.Bands(time.Second)) {
		t.Fatal("valid record rejected")
	}
}
