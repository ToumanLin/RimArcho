package app

import (
	"fmt"
	"path/filepath"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// SaveBackupsID is the managed-directory ID of the save backups folder (12 §4.4, 16 §2.14).
const SaveBackupsID = "save-backups"

// saveBackupKey is the setting that moves the save backups folder; "" is the default,
// <data>/backups/saves (GitHub #53: a data directory on C: filled it).
const saveBackupKey = "saves.backup_dir"

// SaveBackupDir is where save backups go, manual and automatic (12 §4.4): config
// saves.backup_dir, else <data>/backups/saves.
func (a *App) SaveBackupDir() string {
	if v := a.Store.Meta("cfg:" + saveBackupKey); v != "" {
		return v
	}
	return a.defaultSaveBackupDir()
}

func (a *App) defaultSaveBackupDir() string { return filepath.Join(a.Home, "backups", "saves") }

// saveBackupReady is the save backups folder before a write, checked without writing. The
// default folder is created by the write when needed; a folder the player chose that is
// gone (a drive unplugged, the folder moved by hand) is never recreated: the write is
// refused, so backups do not scatter over a folder the player no longer uses (as
// managedRootReady for the Mod folders). A launch only skips its copy (12 §4.4).
func (a *App) saveBackupReady() (string, error) {
	root := a.SaveBackupDir()
	if env.PathKey(root) != env.PathKey(a.defaultSaveBackupDir()) && !dirExists(root) {
		return "", fmt.Errorf("the save backups folder %s is unavailable; reconnect the drive, or locate or move it in settings", root)
	}
	return root, nil
}
