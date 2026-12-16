package view

import (
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// DriveOffer is the window's notice after an update (09 §3): RimArcho now keeps its Mod
// folders on the game's drive, and these of an older version's are still on the local
// folder's drive. It is RimArcho's own old place, not something the player did wrong: the
// notice says what moves where and how much, and offers the move, later, or keeping them.
type DriveOffer struct {
	Title   string        `json:"title"`
	Text    string        `json:"text"`
	From    string        `json:"from"` // the drives, as players name them: C:
	To      string        `json:"to"`
	Root    string        `json:"root"` // where the folders go: D:\RimArcho
	Folders []DriveFolder `json:"folders"`
	Size    string        `json:"size"`           // all of them; "" when not measured
	Free    string        `json:"free,omitempty"` // free on the game's drive
	Room    bool          `json:"room"`           // the game's drive has the room
	Move    string        `json:"move"`           // the button
	Keep    string        `json:"keep"`
}

// DriveFolder is one folder of the notice.
type DriveFolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size string `json:"size,omitempty"`
	// Share is its part of all the bytes moved, for the row's bar (0 when not measured).
	Share float64 `json:"share"`
	From  string  `json:"from"`
	To    string  `json:"to"`
}

// driveName is a drive's root as players name it: C: rather than C:\.
func driveName(root string) string {
	if v := filepath.VolumeName(root); v != "" && strings.TrimRight(root, `\/`) == v {
		return v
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
	from, to := driveName(p.Local), driveName(p.Drive)
	o := &DriveOffer{From: from, To: to, Root: p.Root, Room: true,
		Title: Tf("Keep Mods on %s, beside the game", to),
		Text:  Tf("Older versions of RimArcho kept these on %s. On the game's drive its links stay fast, and the game still starts if %s is wiped.", from, from),
		Move:  Tf("Move to %s", p.Root),
		Keep:  Tf("Keep them on %s", from)}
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
			o.Free = Tf("%s free on %s", SizeText(p.Free), to)
			if o.Room = p.Free >= p.Bytes+app.SpaceMargin; !o.Room {
				o.Free = Tf("only %s free on %s: not enough", SizeText(p.Free), to)
			}
		}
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
