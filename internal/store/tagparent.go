package store

import (
	"database/sql"
	"slices"
	"strings"
)

// Sub-tags (07 §6.1, GitHub #84): a tag of the player's can stand under one other tag, two
// levels at most (Races › Ratkin). Only the tag knows its parent: a Mod keeps the tags it was
// given, and counts as being in the parent of each (Mod.InTags). Names stay unique, so what
// names a tag does not need its parent.

const tagParentSchema = `
CREATE TABLE IF NOT EXISTS tag_parent(tag TEXT PRIMARY KEY COLLATE NOCASE, parent TEXT NOT NULL COLLATE NOCASE);
`

// upgradeTagParent adds the table (schema 52); every tag starts with no parent.
func upgradeTagParent(tx *sql.Tx, _ func(int64, int64)) error {
	_, err := tx.Exec(tagParentSchema)
	return err
}

// TagParents returns the parent of every tag that has one, by lower-cased tag.
func (s *Store) TagParents() (map[string]string, error) {
	return tagParents(s.DB)
}

func tagParents(q interface {
	Query(string, ...any) (*sql.Rows, error)
}) (map[string]string, error) {
	rows, err := q.Query(`SELECT tag, parent FROM tag_parent`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var t, p string
		if err := rows.Scan(&t, &p); err != nil {
			return nil, err
		}
		out[strings.ToLower(t)] = p
	}
	return out, rows.Err()
}

// SetTagParents puts each tag under the parent it is mapped to, or with "" on its own. The
// caller keeps it to two levels.
func (s *Store) SetTagParents(parents map[string]string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for t, p := range parents {
		if err := setTagParent(tx, t, p); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func setTagParent(tx *sql.Tx, tag, parent string) error {
	tag, parent = strings.TrimSpace(tag), strings.TrimSpace(parent)
	if parent == "" {
		_, err := tx.Exec(`DELETE FROM tag_parent WHERE tag=?`, tag)
		return err
	}
	_, err := tx.Exec(`INSERT INTO tag_parent(tag, parent) VALUES(?,?)
		ON CONFLICT(tag) DO UPDATE SET tag=excluded.tag, parent=excluded.parent`, tag, parent)
	return err
}

// SubTags are the tags under one of tags, lower-cased and sorted.
func SubTags(parents map[string]string, tags ...string) []string {
	var out []string
	for t, p := range parents {
		if slices.ContainsFunc(tags, func(x string) bool { return strings.EqualFold(strings.TrimSpace(x), p) }) {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return out
}

// RetagParents is where the tags stand after from became into ("": from was deleted): the
// entries to change, "" for on its own. into keeps its parent, and a new into takes that of
// from, as a rename does. The sub-tags of a deleted tag stand on their own; those of a merged
// one go under into, or beside it when into is a sub-tag itself. known: into is a tag already.
func RetagParents(parents map[string]string, from []string, into string, known bool) map[string]string {
	low := func(t string) string { return strings.ToLower(strings.TrimSpace(t)) }
	gone := map[string]bool{}
	for _, t := range from {
		gone[low(t)] = true
	}
	out := map[string]string{}
	for t := range gone {
		if parents[t] != "" {
			out[t] = ""
		}
	}
	var kids []string
	for _, t := range SubTags(parents, append(slices.Clone(from), into)...) {
		if !gone[t] && t != low(into) {
			kids = append(kids, t)
		}
	}
	if into == "" {
		for _, t := range kids {
			out[t] = ""
		}
		return out
	}
	up := parents[low(into)]
	if up == "" && (!known || gone[low(into)]) && len(kids) == 0 {
		for _, t := range from {
			if p := parents[low(t)]; p != "" && !gone[low(p)] {
				up = p
				break
			}
		}
	}
	if gone[low(up)] || low(up) == low(into) {
		up = ""
	}
	out[low(into)] = up
	for _, t := range kids {
		if out[t] = into; up != "" {
			out[t] = up
		}
	}
	return out
}

// InTags are the tags the Mod counts as having: its own, then the parents of its sub-tags
// that it does not carry itself (07 §6.1).
func (m *Mod) InTags() []string { return withUp(m.Tags, m.TagsUp) }

func withUp(tags, up []string) []string {
	if len(up) == 0 {
		return tags
	}
	return append(slices.Clip(tags), up...)
}

// TagsUp are the parents of tags that are not among them.
func TagsUp(parents map[string]string, tags []string) []string {
	if len(parents) == 0 {
		return nil
	}
	var out []string
	has := func(l []string, p string) bool {
		return slices.ContainsFunc(l, func(t string) bool { return strings.EqualFold(t, p) })
	}
	for _, t := range tags {
		if p := parents[strings.ToLower(t)]; p != "" && !has(tags, p) && !has(out, p) {
			out = append(out, p)
		}
	}
	return out
}
