package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

// 05 §3 "Batch lookups": DefDefiners and TypeDefiners take up to 500 names per query, and
// every name is looked up.
func TestRule05BatchLookupsTake500(t *testing.T) {
	t.Parallel()
	names := make([]string, 1201)
	for i := range names {
		names[i] = fmt.Sprint("n", i)
	}
	var sizes []int
	var seen []string
	chunked(names, func(part []string) error {
		sizes = append(sizes, len(part))
		seen = append(seen, part...)
		return nil
	})
	if !slices.Equal(sizes, []int{500, 500, 201}) || !slices.Equal(seen, names) {
		t.Errorf("queries of %v names", sizes)
	}
}

// 05 §3 "Set file lists": the in-memory cache of fact_set.files by set ID is emptied when the
// database changed (a deleted set's ID may be given to a new set) and holds at most 65,536
// paths.
func TestRule05SetFileCache(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	put := func(id int64, files []string) {
		t.Helper()
		b, _ := json.Marshal(files)
		if _, err := s.DB.Exec(`INSERT INTO fact_set(id,instance_id,kind,content_key,files) VALUES(?,?,?,?,?)`, id, fmt.Sprint("i", id), "def", fmt.Sprint("k", id), string(b)); err != nil {
			t.Fatal(err)
		}
	}
	get := func(id int64) []string {
		t.Helper()
		l, err := s.fileLists(map[int64]bool{id: true})
		if err != nil {
			t.Fatal(err)
		}
		return l[id]
	}
	put(1, []string{"Defs/A.xml"})
	if got := get(1); !slices.Equal(got, []string{"Defs/A.xml"}) {
		t.Fatalf("list %v", got)
	}
	if _, ok := s.setFiles.sets[1]; !ok {
		t.Fatal("a list read with nothing changed is not kept")
	}
	if _, err := s.DB.Exec(`DELETE FROM fact_set WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	put(1, []string{"Defs/B.xml"}) // the ID given to a new set
	if got := get(1); !slices.Equal(got, []string{"Defs/B.xml"}) {
		t.Errorf("after the set's ID was reused: %v, want the new set's list", got)
	}
	for id := int64(10); id < 13; id++ {
		files := make([]string, 30000)
		for i := range files {
			files[i] = fmt.Sprintf("Defs/%d/%d.xml", id, i)
		}
		put(id, files)
	}
	for id := int64(10); id < 13; id++ {
		if got := get(id); len(got) != 30000 {
			t.Fatalf("set %d: %d paths", id, len(got))
		}
	}
	if s.setFiles.n > 1<<16 {
		t.Errorf("the cache holds %d paths, over 65,536", s.setFiles.n)
	}
}
