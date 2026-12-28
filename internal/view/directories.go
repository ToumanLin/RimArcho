package view

import (
	"fmt"
	"path/filepath"

	"github.com/ToumanLin/RimArcho/internal/app"
)

func DirectoryLabel(d app.ManagedDirectory) string {
	switch d.Kind {
	case "game":
		return Tf("Game folder (%s)", d.Label)
	case "workshop":
		return T("Workshop folder")
	case "steamcmd":
		return Tf("SteamCMD folder (%s)", d.Label)
	case "extra":
		return Tf("Other mod folder (%s)", d.Label)
	case "lock":
		return T("Backup library (mods)")
	case "source":
		return T("Source library")
	case "packs":
		return T("Where packs are kept")
	case "monitor":
		return T("Archo Monitor folder")
	case "tool", "steamcmd-tool":
		return T("SteamCMD program folder")
	case app.SteamCMDModsID:
		// where SteamCMD puts the Mods it downloads, not the program (11 §1 item 3)
		return T("SteamCMD mod downloads")
	case app.SubscribedLabel:
		return T("Subscription downloads")
	case app.SaveBackupsID:
		return T("Save backups")
	default:
		return d.Label
	}
}

func DirectoryNeedsLocation(d app.ManagedDirectory) bool {
	return d.Status != "ok" && d.Status != "unused"
}

// DirectoriesToLocate is what the startup check asks to locate: one row per folder. Game
// Configs on one game folder move together when it is located (03 §6), so they share one
// row named after all of them (regression 2026-12-11 W2 bug 4: five rows for one folder).
// Rows that need no location stay as they are.
func DirectoriesToLocate(dirs []app.ManagedDirectory) []app.ManagedDirectory {
	var out []app.ManagedDirectory
	seen := map[string]int{}
	for _, d := range dirs {
		if d.Status == app.DirectoryNoProgram {
			continue // it is where it was; the start page says it cannot start
		}
		if d.Kind == "game" && d.Path != "" && DirectoryNeedsLocation(d) {
			k := filepath.Clean(d.Path) // Game Configs of one installation share its GameRoot
			if i, ok := seen[k]; ok {
				out[i].Label += ", " + d.Label
				continue
			}
			seen[k] = len(out)
		}
		out = append(out, d)
	}
	return out
}

// DirectoryGroup lists actual resolved paths, including the defaults before first use.
func DirectoryGroup(a *app.App) SettingGroup {
	g := SettingGroup{Title: T("Managed directories")}
	dirs, err := a.ManagedDirectories()
	if err != nil {
		g.Items = append(g.Items, SettingItem{Key: "directory.error", Label: T("Directory check failed"), Note: err.Error()})
		g.Key, g.Summary, g.Attention = GroupFolders, facts(T("Directory check failed")), AttentionAmber
		return g
	}
	// One note for the whole group; a row only says what is different about it.
	g.Note = T("Locate it if moved manually, or move it to a new location")
	var shown []app.ManagedDirectory
	for _, d := range dirs {
		// the backup library is a word to learn only once something is kept (16 §2.14)
		if d.Kind == "lock" && d.Status == "unused" {
			continue
		}
		note := ""
		if d.Status == app.DirectoryNoProgram {
			note = Tf("Game program missing: %s", d.Label)
		} else if DirectoryNeedsLocation(d) {
			note = T("Directory unavailable. Enter its new location or reconnect the drive.")
		} else if d.Status == "unused" {
			note = T("Not used yet")
		}
		item := SettingItem{Label: DirectoryLabel(d), Value: d.Path, ValuePath: true, Edit: "directory", Directory: d.ID,
			Argv: []string{"folder", "set", d.ID, "{}"}, MoveArgv: []string{"folder", "move", d.ID, "{}"}, Note: note, Configs: d.Configs}
		if !DirectoryNeedsLocation(d) {
			item.Disk = diskMeter(d.Path)
		}
		if d.ID == "source" {
			item.ValueNote = SizeText(a.Store.SourceLibraryBytes())
			item.Actions = []SettingAction{
				{Label: T("Remove unused"), Argv: []string{"source", "clean", "--yes"}, Confirm: T("Remove unused folders from the source library")},
				{Label: T("Decompile the current list's mods"), Argv: []string{"source", "decompile", "--active"}},
			}
		}
		if d.Kind == "steamcmd" || d.Kind == "extra" {
			item.Actions = []SettingAction{{Label: T("Remove"), Argv: []string{"folder", "remove", "src:" + d.Label},
				Confirm: T("RimArcho forgets this folder. Its files stay where they are.")}}
		}
		g.Items = append(g.Items, item)
		shown = append(shown, d)
	}
	g.Folds = folderFolds(a, g.Items, shown)
	// The Settings list's row (16 §2.14 "Layout"): "6 folders  1 unavailable", one line;
	// amber while a folder is unavailable or a drive has under 10 GB.
	missing := 0
	for _, d := range shown {
		if DirectoryNeedsLocation(d) {
			missing++
		}
	}
	g.Key, g.Attention = GroupFolders, AttentionNone
	g.Summary = facts(folderCount(len(shown)))
	if missing > 0 {
		g.Summary, g.Attention = append(g.Summary, Tf("%d unavailable", missing)), AttentionAmber
	}
	if d := lowestDisk(g.Items); d != nil && d.Low {
		g.Attention = AttentionAmber
	}
	return g
}

// DiskMeter is a drive's space: the GUI draws used and free (amber when low) and prints
// Text, which also names it.
type DiskMeter struct {
	Free  int64  `json:"free"`
	Total int64  `json:"total"`
	Low   bool   `json:"low,omitempty"` // under 10 GB free, the first-run guide's limit
	Text  string `json:"text"`
}

func diskMeter(path string) *DiskMeter {
	free, total := app.DiskSpace(path)
	if free < 0 || total <= 0 {
		return nil
	}
	return &DiskMeter{Free: free, Total: total, Low: free < 10<<30, Text: Tf("%s free of %s", driveSize(free), driveSize(total))}
}

// driveSize is SizeText with terabytes, which drives reach and Mods do not.
func driveSize(n int64) string {
	if n >= 1<<40 {
		return fmt.Sprintf("%.1f TB", float64(n)/(1<<40))
	}
	return SizeText(n)
}

// directoryCode marks the needs directoryNeeds makes, which RefreshDirectories replaces.
const directoryCode = "directory"

func directoryNeeds(a *app.App) []Need {
	dirs, err := a.ManagedDirectories()
	if err != nil {
		return []Need{{code: directoryCode, Group: GroupConfirm, Title: T("Directory check failed"), Text: err.Error(), Why: err.Error(), Status: StatusWarn, Counted: true}}
	}
	var out []Need
	for _, d := range dirs {
		if !DirectoryNeedsLocation(d) {
			continue
		}
		title := Tf("Locate %s", DirectoryLabel(d))
		why := T("The saved directory is unavailable or has changed. Enter its new location in Settings. Playing still works.")
		why += "  " + d.Path
		if d.Status == app.DirectoryNoProgram {
			title = Tf("Game program missing: %s", d.Label)
			why = Tf("%s holds no game program, so this Game Config cannot start. Verify the game's files, or choose its current folder.", d.Path)
		}
		out = append(out, Need{code: directoryCode, Group: GroupConfirm, Title: title, Text: title + "  " + d.Path, Why: why,
			Status: StatusWarn, Counted: true, Actions: []Action{{Kind: ActLocateDirectory, Key: "o", Label: T("Locate directory"), Refs: []string{d.ID}, Lines: append([]string{d.Path}, d.Configs...)},
				{Kind: ActView, Key: "v", Label: T("Directory details"), Argv: []string{"folder", "check"}}}})
	}
	return out
}
