package store

import "database/sql"

// upgradeModGroups gives lists, their undo steps and their versions a place for groups
// beside the entries (schema 50, GitHub #98); no stored list changes.
func upgradeModGroups(tx *sql.Tx, _ func(int64, int64)) error {
	for _, t := range []string{"workspace", "workspace_undo", "loadout_version"} {
		var has int
		if err := tx.QueryRow(`SELECT count(*) FROM pragma_table_info(?) WHERE name='mod_groups'`, t).Scan(&has); err != nil {
			return err
		}
		if has > 0 {
			continue
		}
		if _, err := tx.Exec(`ALTER TABLE ` + t + ` ADD COLUMN mod_groups TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	return nil
}

// groupsOf is a plan's stored groups ("" for none, or no workspace yet).
func groupsOf(tx *sql.Tx, plan int64) (string, error) {
	var g string
	err := tx.QueryRow(`SELECT mod_groups FROM workspace WHERE plan_id=?`, plan).Scan(&g)
	if err == sql.ErrNoRows {
		err = nil
	}
	return g, err
}
