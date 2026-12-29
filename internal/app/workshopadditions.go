package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// RimArcho's additions to steamDB (08 §2.3): RimSort's file is updated a few times a year, and
// a pull request to it can wait for weeks. ToumanLin/rimarcho-workshop-database holds the
// packageIds steamDB lacks or lists differently, each read from the item's own About.xml.

// additionsURL is the published file, in steamDB's own shape.
var additionsURL = "https://raw.githubusercontent.com/ToumanLin/rimarcho-workshop-database/main/additions.json"

// additionsPath is the stored copy beside steamDB.
func (a *App) additionsPath() string {
	return filepath.Join(a.Home, "cache", "steamDB.additions.json")
}

type additionEntry struct {
	PackageID looseString `json:"packageId"`
	Name      looseString `json:"name"`
	SteamName looseString `json:"steamName"`
}

// updateAdditions returns the additions to lay over a steamDB from steamSrc, and whether they
// are a new download to store. A download that fails keeps the stored copy: it never stops a
// community data update. A steamDB the player chose is used as it is, without additions.
func (a *App) updateAdditions(steamSrc string) (b []byte, fresh bool) {
	if steamSrc != Datasets[1].URL {
		return nil, false
	}
	stored, err := os.ReadFile(a.additionsPath())
	if err != nil || !validAdditions(stored) {
		stored = nil
	}
	b = a.publishedFile(additionsURL, validAdditions)
	if b == nil || bytes.Equal(b, stored) {
		return stored, false
	}
	return b, true
}

// validAdditions: a database of Workshop IDs that each have a packageId. It may be empty,
// once steamDB has them all.
func validAdditions(b []byte) bool {
	entries := readAdditions(b)
	for id, e := range entries {
		if !isDigits(id) || e.PackageID == "" {
			return false
		}
	}
	return entries != nil
}

func readAdditions(b []byte) map[string]additionEntry {
	var v struct {
		Database map[string]additionEntry `json:"database"`
	}
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	return v.Database
}
