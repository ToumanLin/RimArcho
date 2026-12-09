package view

import (
	"encoding/json"
	"fmt"
	"sort"
)

// ReasonMap is each row's reasons (Needs.Reasons), by Mod id or missing entry's pkg: ref.
// An item about many Mods gives each of its rows the same reason, with the item's whole
// text and actions: sent row by row, one Mod that 600 others need was 45 MB of the window's
// toggle reply and twice that in its workspace read (18 §2 "Common operations"). The page
// gets each distinct reason once, in "list", and each row's reasons as indexes into it,
// in "at" (reasons.js reasonMap reads both this and the plain map).
type ReasonMap map[string][]Reason

type reasonKey struct {
	shared          int
	status, section int
	text            string
}

func (m ReasonMap) MarshalJSON() ([]byte, error) {
	if m == nil {
		return []byte("null"), nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := struct {
		List []Reason         `json:"list"`
		Rows map[string][]int `json:"at"`
	}{List: []Reason{}, Rows: make(map[string][]int, len(m))}
	at := map[reasonKey]int{}
	for _, k := range keys {
		idx := make([]int, 0, len(m[k]))
		for _, r := range m[k] {
			if r.shared == 0 {
				idx = append(idx, len(out.List))
				out.List = append(out.List, r)
				continue
			}
			key := reasonKey{r.shared, r.Status, r.Section, r.Text}
			i, ok := at[key]
			if !ok {
				i = len(out.List)
				at[key] = i
				out.List = append(out.List, r)
			}
			idx = append(idx, i)
		}
		out.Rows[k] = idx
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads MarshalJSON's form back (each row gets its own copy), and the plain map.
func (m *ReasonMap) UnmarshalJSON(b []byte) error {
	var wire struct {
		List []Reason         `json:"list"`
		Rows map[string][]int `json:"at"`
	}
	if err := json.Unmarshal(b, &wire); err == nil && wire.Rows != nil {
		out := make(ReasonMap, len(wire.Rows))
		for k, is := range wire.Rows {
			rs := make([]Reason, 0, len(is))
			for _, i := range is {
				if i < 0 || i >= len(wire.List) {
					return fmt.Errorf("reason %d of %d", i, len(wire.List))
				}
				rs = append(rs, wire.List[i])
			}
			out[k] = rs
		}
		*m = out
		return nil
	}
	var plain map[string][]Reason
	if err := json.Unmarshal(b, &plain); err != nil {
		return err
	}
	*m = plain
	return nil
}
