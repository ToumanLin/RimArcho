package app

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A Bundle is a translation pack for many Mods that links none of them (05 §5.8): steamDB
// cannot see what it translates, but its LoadFolders.xml names each Mod and keeps that Mod's
// translation in a folder named after the Mod's Workshop ID ("Data/Name - 2560931731/1.6").
type Bundle struct {
	Lang       string // language key
	WorkshopID string // the bundle's own
	Title      string
	// LoadFolders is where the bundle's LoadFolders.xml is published.
	LoadFolders string
}

// Bundles are the bundles the published map adds. RimWorld Mod Korean (RMK) is how Korean
// players get Mod translations: about 3,300 Mods in one item, 67,702 subscribers on
// 2026-12-08, against 16 Korean packs the steamDB links find.
var Bundles = []Bundle{
	{Lang: "korean", WorkshopID: "3079466972", Title: "Rimworld Mod Korean",
		LoadFolders: "https://raw.githubusercontent.com/RimWorldKorea/RMK/main/LoadFolders.xml"},
}

// BundleFrom is the oldest game version whose folders count: a bundle keeps folders for
// versions no one plays, which may translate an older form of a Mod.
const BundleFrom = "1.5"

// bundleWorkshop is the Workshop ID at the end of a folder's name, before an optional
// version folder.
var bundleWorkshop = regexp.MustCompile(` - (\d{6,})(?:/[^/]*)?$`)

// AddBundle adds to the map the Mods b's LoadFolders.xml loads a translation folder for, under
// game version BundleFrom or newer: a folder loaded only with one Mod (IfModActive) whose name
// ends in a Workshop ID. It returns how many Mods it added b for.
func (m *PackMap) AddBundle(b Bundle, loadFolders []byte) (int, error) {
	var doc struct {
		Versions []struct {
			XMLName xml.Name
			Items   []struct {
				If     string `xml:"IfModActive,attr"`
				Folder string `xml:",chardata"`
			} `xml:"li"`
		} `xml:",any"`
	}
	if err := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(loadFolders, []byte("\xef\xbb\xbf")))).Decode(&doc); err != nil {
		return 0, err
	}
	if m.Langs == nil {
		m.Langs = map[string]map[string][]string{}
	}
	if m.Titles == nil {
		m.Titles = map[string]string{}
	}
	lm := m.Langs[b.Lang]
	if lm == nil {
		lm = map[string][]string{}
		m.Langs[b.Lang] = lm
	}
	n := 0
	for _, v := range doc.Versions {
		if !versionAtLeast(strings.TrimPrefix(v.XMLName.Local, "v"), BundleFrom) {
			continue
		}
		for _, it := range v.Items {
			mods := strings.Split(it.If, ",")
			if strings.TrimSpace(it.If) == "" || len(mods) != 1 {
				continue // loaded always, or with two Mods (a compatibility part)
			}
			hit := bundleWorkshop.FindStringSubmatch(strings.TrimSpace(it.Folder))
			if hit == nil || hit[1] == b.WorkshopID || slices.Contains(lm[hit[1]], b.WorkshopID) {
				continue
			}
			lm[hit[1]] = append(lm[hit[1]], b.WorkshopID)
			n++
		}
	}
	if n > 0 {
		m.Titles[b.WorkshopID] = b.Title
	}
	return n, nil
}

// versionAtLeast compares game versions "major.minor".
func versionAtLeast(v, min string) bool {
	parse := func(s string) (int, int, bool) {
		a, c, ok := strings.Cut(s, ".")
		x, e1 := strconv.Atoi(a)
		y, e2 := strconv.Atoi(c)
		return x, y, ok && e1 == nil && e2 == nil
	}
	x, y, ok := parse(v)
	mx, my, _ := parse(min)
	return ok && (x > mx || x == mx && y >= my)
}
