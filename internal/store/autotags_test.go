package store

import (
	"path/filepath"
	"testing"
)

// 07 §6.1: the player's answers to suggestions are kept apart from their tags: a suggestion
// switched off everywhere, shown under one of their tags, or hidden for one Mod; each can be
// undone. When Lineages merge, a suggestion hidden on either stays hidden on the kept one.
func TestRule07AutoTagChoicesKeptAndMerged(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "rimarcho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.SetAutoTagOff("weapons", true))
	must(s.SetAutoTagMap("looks", "  hair  "))
	must(s.HideAutoTag("lx", "genes", true))
	must(s.HideAutoTag("ly", "races", true))
	must(s.HideAutoTag("ly", "genes", true))
	c, err := s.AutoTagChoices()
	must(err)
	if !c.Off["weapons"] || c.Mapped["looks"] != "hair" || !c.Hidden["lx"]["genes"] || !c.Hidden["ly"]["races"] {
		t.Fatalf("choices: %+v", c)
	}
	tags, err := s.TagCounts("")
	must(err)
	if len(tags) != 0 {
		t.Fatalf("answers are not player tags: %v", tags)
	}
	tx, err := s.DB.Begin()
	must(err)
	must(mergePlayerData(tx, map[string]string{"ly": "lx"}))
	must(tx.Commit())
	c, err = s.AutoTagChoices()
	must(err)
	if !c.Hidden["lx"]["genes"] || !c.Hidden["lx"]["races"] || len(c.Hidden["ly"]) != 0 {
		t.Fatalf("after merge: %+v", c.Hidden)
	}
	must(s.SetAutoTagOff("weapons", false))
	must(s.SetAutoTagMap("looks", ""))
	must(s.HideAutoTag("lx", "genes", false))
	c, err = s.AutoTagChoices()
	must(err)
	if c.Off["weapons"] || c.Mapped["looks"] != "" || c.Hidden["lx"]["genes"] || !c.Hidden["lx"]["races"] {
		t.Fatalf("undone: %+v", c)
	}
}

// 07 §6.1: worked-out suggestions are cached per pair of fact sets and rule version; a
// cache row whose Def set is gone is dropped on the next save.
func TestRule07AutoTagCacheBySets(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "rimarcho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.DB.Exec(`INSERT INTO fact_set(id, instance_id, kind, content_key) VALUES(7, 'a', 'def', 'k')`); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAutoTags(map[[2]int64]string{{7, 0}: `[{"id":"looks"}]`, {99, 0}: `[]`}); err != nil {
		t.Fatal(err)
	}
	got, err := s.CachedAutoTags([][2]int64{{7, 0}, {99, 0}})
	if err != nil {
		t.Fatal(err)
	}
	if got[[2]int64{7, 0}] != `[{"id":"looks"}]` {
		t.Fatalf("cache: %v", got)
	}
	if _, ok := got[[2]int64{99, 0}]; ok {
		t.Fatalf("a gone set's row was kept: %v", got)
	}
}
