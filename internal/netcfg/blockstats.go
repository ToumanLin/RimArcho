package netcfg

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// BlockStats counts logical network blocks, not HTTP requests or disk reuse.
// Bytes is compressed payload accepted after verification, local IPC only.
type BlockStats struct {
	Local, HTTPS, Miss, Recovered, Bytes int64
}

func (b BlockStats) valid() bool {
	return b.Local >= 0 && b.HTTPS >= 0 && b.Miss >= 0 && b.Recovered >= 0 &&
		b.Local <= 1000000 && b.HTTPS <= 1000000 && b.Miss <= 1000000 &&
		b.Recovered <= b.Miss && b.Recovered <= b.HTTPS && b.Local+b.HTTPS+b.Miss > 0 &&
		b.Bytes >= 0 && b.Bytes <= (b.Local+b.HTTPS)*(8<<20)
}

func (b *BlockStats) Add(n BlockStats) {
	if !n.valid() {
		return
	}
	b.Local += n.Local
	b.HTTPS += n.HTTPS
	b.Miss += n.Miss
	b.Recovered += n.Recovered
	b.Bytes += n.Bytes
}

func (b BlockStats) Bands(elapsed time.Duration) string {
	if !b.valid() {
		return ""
	}
	speed := "na"
	if b.Bytes > 0 && elapsed > 0 {
		rate := float64(b.Bytes) / (1 << 20) / elapsed.Seconds()
		for i, limit := range []float64{0.25, 1, 2, 4, 8, 16, 32, 64, 1e20} {
			if rate < limit {
				speed = strconv.Itoa(i)
				break
			}
		}
	}
	return fmt.Sprintf("%d/%d/%d/%d/%s", b.Local, b.HTTPS, b.Miss, b.Recovered, speed)
}

func ValidBlockBands(s string) bool {
	parts := strings.Split(s, "/")
	if len(parts) != 5 {
		return false
	}
	var b BlockStats
	for i, p := range []*int64{&b.Local, &b.HTTPS, &b.Miss, &b.Recovered} {
		n, e := strconv.ParseInt(parts[i], 10, 64)
		if e != nil || strconv.FormatInt(n, 10) != parts[i] {
			return false
		}
		*p = n
	}
	return b.valid() && (parts[4] == "na" || b.Local+b.HTTPS > 0 && len(parts[4]) == 1 && strings.Contains("012345678", parts[4]))
}
