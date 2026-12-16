package view

import (
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// DriveOffer is the window's notice after an update and the start page's line (09 §3):
// RimArcho now keeps its Mod folders on the game's drive, and these of an older version's
// are still on the local folder's drive. It is RimArcho's own old place, not something the
// player did wrong. The sentences name drives only, never paths; the one path is Root, where
// the folders go, which the player can change.
type DriveOffer struct {
	Title   string        `json:"title"`
	Text    string        `json:"text"`
	Root    string        `json:"root"` // where the folders go: D:\RimArcho, or the player's folder
	Folders []DriveFolder `json:"folders"`
	Size    string        `json:"size"`           // all of them; "" when not measured
	Free    string        `json:"free,omitempty"` // free where they go
	Room    bool          `json:"room"`           // there is the room
	// Warn: what stops or questions the move, in a word: no room, not the game's drive.
	Warn string `json:"warn,omitempty"`
	Keep string `json:"keep"`
	Move string `json:"move"`
}

// DriveFolder is one folder of the notice: its row shows the name, a bar and the size; From
// and To are the row's hover.
type DriveFolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size string `json:"size,omitempty"`
	// Share is its part of all the bytes moved, for the row's bar (0 when not measured).
	Share float64 `json:"share"`
	From  string  `json:"from"`
	To    string  `json:"to"`
}

// driveLetter is a drive as players say it: D for D:\ (also for a volume mounted in a folder
// of D:); a path without a drive letter (Unix) stays whole.
func driveLetter(root string) string {
	if v := filepath.VolumeName(root); len(v) == 2 && v[1] == ':' {
		return strings.ToUpper(v[:1])
	}
	if t := strings.TrimRight(root, `\/`); t != "" {
		return t
	}
	return root
}

// DriveFolderName names one of RimArcho's Mod folders shortly, by its directory ID.
func DriveFolderName(id string) string {
	switch id {
	case "lock":
		return T("Backup library")
	case "packs":
		return T("Packs")
	case "monitor":
		return T("Archo Monitor")
	case app.SubscribedLabel:
		return T("Subscription downloads")
	case app.SteamCMDModsID:
		return T("SteamCMD mod downloads")
	}
	return id
}

// BuildDriveOffer is the notice for plan, nil without one. A plan without sizes (the start
// page's line) leaves Size empty.
func BuildDriveOffer(p *app.DriveMovePlan) *DriveOffer {
	if p == nil || len(p.Folders) == 0 {
		return nil
	}
	from, to := driveLetter(p.Local), driveLetter(p.Drive)
	o := &DriveOffer{Root: p.Root, Room: true,
		Title: T("Move your Mods to the game's drive"),
		Text:  Tf("Earlier versions of RimArcho ignored where the game was and kept Mod backups on drive %[1]s, but your game is installed on drive %[2]s.", from, to),
		Keep:  Tf("Keep them on drive %s", from), Move: T("Move")}
	for _, f := range p.Folders {
		d := DriveFolder{ID: f.ID, Name: DriveFolderName(f.ID), From: f.From, To: f.To}
		if f.Bytes >= 0 {
			d.Size = SizeText(f.Bytes)
			if p.Bytes > 0 {
				d.Share = float64(f.Bytes) / float64(p.Bytes)
			}
		}
		o.Folders = append(o.Folders, d)
	}
	if p.Bytes >= 0 && p.Folders[0].Bytes >= 0 {
		o.Size = SizeText(p.Bytes)
		if p.Free >= 0 {
			o.Free = SizeText(p.Free)
			o.Room = p.Free >= p.Bytes+app.SpaceMargin
		}
	}
	switch {
	case !o.Room:
		o.Warn = T("Not enough room on this drive for the copy.")
	case !p.OnGameDrive:
		o.Warn = Tf("This folder is not on drive %s, where the game is.", to)
	}
	return o
}

// DriveMovedText says what a move to the game's drive did.
func DriveMovedText(p *app.DriveMovePlan) string {
	if p == nil || len(p.Folders) == 0 {
		return T("Nothing was moved")
	}
	var names []string
	for _, f := range p.Folders {
		names = append(names, DriveFolderName(f.ID))
	}
	return Tf("Moved %s (%s) to %s", strings.Join(names, T(", ")), SizeText(p.Bytes), p.Root)
}
