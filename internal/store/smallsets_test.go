package store

import (
	"database/sql"
	"fmt"
	"testing"
)

// Small sets share a chunk; no chunk goes past analysisChunkRows unless one set alone
// does, and the sets keep their order.
func TestSmallSetsChunks(t *testing.T) {
	var chunks [][]int
	var order []int
	b := &smallSets{chunk: func(write func(*sql.Tx) error) error {
		chunks = append(chunks, nil)
		return write(nil)
	}}
	sizes := []int{0, 0, 3000, 999, 1, 3999, 0, 5000, 10}
	for i, rows := range sizes {
		if err := b.add(rows, func(*stageTx) error {
			chunks[len(chunks)-1] = append(chunks[len(chunks)-1], rows+1)
			order = append(order, i)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.flush(); err != nil {
		t.Fatal(err)
	}
	for _, c := range chunks {
		sum := 0
		for _, r := range c {
			sum += r
		}
		if sum > analysisChunkRows && len(c) > 1 {
			t.Errorf("chunk %v: %d rows", c, sum)
		}
	}
	if got := fmt.Sprint(chunks); got != "[[1 1 3001] [1000 2] [4000] [1] [5001] [11]]" {
		t.Errorf("chunks %s", got)
	}
	for i := range order {
		if order[i] != i {
			t.Fatalf("order %v", order)
		}
	}
}
