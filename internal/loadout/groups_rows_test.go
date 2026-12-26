package loadout

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"os"
	"testing"
)

// groupRowsCase is a list with groups and the lines it shows as: a heading is minus its id.
type groupRowsCase struct {
	Groups Groups `json:"groups"`
	Of     []int  `json:"of"`
	In     []int  `json:"in"`
	Rows   []int  `json:"rows"`
}

// Rule 07 §2.6: a group shows as one block, its longest run of Mods, under one heading, a
// sub-group's inside its group's; every entry shows once and in the list's order, every group
// has its heading once, empty ones too. The cases are also the window's (listgroups.js, which
// works the same out itself: testdata/listgroups.mjs), so both show one list alike. After a
// change: UPDATE_GROUP_ROWS=1 go test ./internal/loadout -run GroupRows.
func TestRule07GroupRowsSharedWithWindow(t *testing.T) {
	const file = "testdata/group-rows.json"
	r := rand.New(rand.NewPCG(98, 1))
	var cases []groupRowsCase
	for range 60 {
		var g Groups
		for id := 1; id <= r.IntN(6); id++ {
			x := Group{ID: id, Name: string(rune('A' + id))}
			if up := g.ByID(r.IntN(id)); up != nil && up.In == 0 && r.IntN(2) == 0 {
				x.In = up.ID
			}
			g = append(g, x)
		}
		of, last := make([]int, r.IntN(14)), 0
		for i := range of {
			if r.IntN(3) == 0 {
				last = r.IntN(len(g) + 1)
			}
			of[i] = last
		}
		p := g.PlaceOf(of)
		c := groupRowsCase{Groups: g, Of: of, In: p.In, Rows: []int{}}
		seen, next := map[int]bool{}, 0
		for _, row := range g.Rows(p) {
			if row.Group != 0 {
				if seen[row.Group] {
					t.Fatalf("group %d has two headings: %+v", row.Group, c)
				}
				seen[row.Group] = true
				c.Rows = append(c.Rows, -row.Group)
				continue
			}
			if row.Entry != next {
				t.Fatalf("entry %d shows where %d should: %+v", row.Entry, next, c)
			}
			next++
			c.Rows = append(c.Rows, row.Entry)
		}
		if next != len(of) || len(seen) != len(g) {
			t.Fatalf("%d of %d entries, %d of %d groups: %+v", next, len(of), len(seen), len(g), c)
		}
		cases = append(cases, c)
	}
	want, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	want = append(bytes.ReplaceAll(want, []byte(`},{"groups"`), []byte("},\n{\"groups\"")), '\n')
	if os.Getenv("UPDATE_GROUP_ROWS") != "" {
		if err := os.WriteFile(file, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Fatalf("%s is not what Go works out", file)
	}
}
