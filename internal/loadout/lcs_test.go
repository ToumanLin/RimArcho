package loadout

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"testing"
)

// fullLCS is lcs as it was before the head and tail were taken first: the whole table.
func fullLCS(a, b []string) map[string]bool {
	n, m := len(a), len(b)
	dp := make([][]int32, n+1)
	for i := range dp {
		dp[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	keep := map[string]bool{}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case a[i] == b[j]:
			keep[a[i]] = true
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			j++
		}
	}
	return keep
}

// The history's diff keeps the entries the full table kept, whatever was moved, added or
// removed: taking the common head and tail first changes only the time (18 §2).
func TestLCSHeadTailSameAsFullTable(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for round := 0; round < 3000; round++ {
		n := r.IntN(40)
		a := make([]string, n)
		for i := range a {
			a[i] = fmt.Sprint("m", i)
		}
		b := append([]string(nil), a...)
		for e := r.IntN(5); e > 0 && len(b) > 0; e-- {
			switch r.IntN(3) {
			case 0: // move
				i, j := r.IntN(len(b)), r.IntN(len(b))
				x := b[i]
				b = append(b[:i], b[i+1:]...)
				b = append(b[:j], append([]string{x}, b[j:]...)...)
			case 1: // remove
				i := r.IntN(len(b))
				b = append(b[:i], b[i+1:]...)
			default: // add
				i := r.IntN(len(b) + 1)
				b = append(b[:i], append([]string{fmt.Sprint("new", round, e)}, b[i:]...)...)
			}
		}
		if got, want := lcs(a, b), fullLCS(a, b); !maps.Equal(got, want) {
			t.Fatalf("%v → %v: %v, full table %v", a, b, got, want)
		}
	}
}
