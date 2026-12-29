package view

import (
	"os"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// settings › uninstall RimArcho (16 §2.14): the plan as both interfaces show it — one row per step, the
// player's choices on the rows that have them, then the same rows as the report.

// UninstallChoice is the player's answers (app.UninstallOptions for the page).
type UninstallChoice struct {
	KeepLocked    bool   `json:"keepLocked"`
	LockedTo      string `json:"lockedTo"`
	RemovePacks   bool   `json:"removePacks"`
	PacksTo       string `json:"packsTo"`
	RemoveSaves   bool   `json:"removeSaves"`
	SavesTo       string `json:"savesTo"`
	RemoveGames   bool   `json:"removeGames"`
	RestoreBackup bool   `json:"restoreBackup"`
}

// Options are the answers for app.Uninstall.
func (c UninstallChoice) Options() app.UninstallOptions {
	return app.UninstallOptions{KeepLocked: c.KeepLocked, LockedTo: c.LockedTo, RemovePacks: c.RemovePacks, PacksTo: c.PacksTo,
		RemoveSaves: c.RemoveSaves, SavesTo: c.SavesTo, RemoveGames: c.RemoveGames, RestoreBackup: c.RestoreBackup}
}

// UninstallPage is the plan, or after a run the report.
type UninstallPage struct {
	Steps        []UnStep               `json:"steps"`
	Confirmation *UninstallConfirmation `json:"confirmation,omitempty"`
	Envs         []string               `json:"envs"`     // where kept copies can go
	LockedTo     string                 `json:"lockedTo"` // the environment they go to
	SavesTo      string                 `json:"savesTo"`
	PacksTo      string                 `json:"packsTo"`
	Blocked      string                 `json:"blocked,omitempty"` // why it cannot run now
	// After a run.
	Ran    bool   `json:"ran,omitempty"`
	Failed int    `json:"failed,omitempty"`
	Result string `json:"result,omitempty"`
}

// UnStep is one step. Toggle names the answer its checkbox sets ("" none): checked is On.
type UnStep struct {
	Key    string   `json:"key"`
	Title  string   `json:"title"`
	Text   string   `json:"text"`
	Size   string   `json:"size,omitempty"`
	Toggle string   `json:"toggle,omitempty"`
	Label  string   `json:"label,omitempty"` // the checkbox's words
	On     bool     `json:"on,omitempty"`
	Items  []UnItem `json:"items"`
}

// UnItem is one folder or file of a step.
type UnItem struct {
	Path  string `json:"path"`
	To    string `json:"to,omitempty"`
	Name  string `json:"name,omitempty"`
	Verb  string `json:"verb"`
	Size  string `json:"size,omitempty"`
	Note  string `json:"note,omitempty"`
	Done  bool   `json:"done,omitempty"`
	Later bool   `json:"later,omitempty"`
	Err   string `json:"err,omitempty"`
}

var unTitles = map[string]string{
	app.UnAccounts: "Account sessions", app.UnTextures: "Optimized textures",
	app.UnLinks: "RimArcho's links", app.UnModsConfig: "Game mod lists", app.UnLocked: "Mod copies in the backup library",
	app.UnMonitor: "Archo Monitor", app.UnLooks: "RimArcho Looks Preference and RimArcho Styles Preference", app.UnPacks: "Packs", app.UnSaves: "Own saves", app.UnGames: "Downloaded games",
	app.UnSteamCMD: "SteamCMD", app.UnData: "RimArcho's data", app.UnProgram: "Program",
	app.UnSource: "Source library",
}

var unVerbs = map[string]string{
	"forget-accounts": "Forget sessions", "forget-agent-key": "Remove the API key", app.DoDDS: "Delete recorded DDS permanently",
	app.DoUnlink: "Unlink", app.DoClean: "Clean", app.DoRestore: "Restore backup", app.DoTrash: "Recycle bin", app.DoMove: "Move",
	app.DoKeep: "Keep", app.DoDelete: "Delete", app.DoLater: "After closing", app.DoLeave: "Left alone",
}

// UninstallTitle names a step.
func UninstallTitle(key string) string { return T(unTitles[key]) }

// UninstallView builds the page from a plan (or a report: ran).
func UninstallView(p *app.UninstallPlan, ran bool) *UninstallPage {
	o := p.Options
	sizePrefix := ""
	if p.EstimatedSizes {
		sizePrefix = "≈ "
	}
	pg := &UninstallPage{Envs: p.Envs, LockedTo: p.LockedTo, SavesTo: p.SavesTo, PacksTo: p.PacksTo, Ran: ran}
	if pg.LockedTo == "" && len(p.Envs) > 0 {
		pg.LockedTo = p.Envs[0]
	}
	if err := p.Blocked(); err != nil && !ran {
		pg.Blocked = Humanize(nil, strings.TrimPrefix(err.Error(), app.ErrUninstallBlocked.Error()+": "))
	}
	for _, s := range p.Steps {
		st := UnStep{Key: s.Key, Title: T(unTitles[s.Key]), Text: uninstallText(p, s)}
		if b := s.Bytes(); b > 0 {
			st.Size = sizePrefix + render.Size(b)
		}
		switch s.Key {
		case app.UnModsConfig:
			for _, it := range s.Items {
				if _, err := os.Stat(it.Path + loadout.BackupSuffix); err == nil {
					st.Toggle, st.Label, st.On = "restoreBackup", T("Put back the list from before RimArcho's last save instead"), o.RestoreBackup
				}
			}
		case app.UnLocked:
			st.Toggle, st.Label, st.On = "keepLocked", T("Keep them as ordinary mods"), o.KeepLocked
		case app.UnPacks:
			st.Toggle, st.Label, st.On = "removePacks", T("Delete (recycle bin)"), o.RemovePacks
		case app.UnSaves:
			st.Toggle, st.Label, st.On = "removeSaves", T("Delete (recycle bin)"), o.RemoveSaves
		case app.UnGames:
			st.Toggle, st.Label, st.On = "removeGames", T("Delete (recycle bin)"), o.RemoveGames
		}
		for _, it := range s.Items {
			verb := unVerbs[it.Do]
			if it.Do == app.DoLater && p.AtOnce {
				verb = unVerbs[app.DoDelete]
			}
<<<<<<< HEAD
			u := UnItem{Path: it.Path, To: it.To, Name: it.Name, Verb: T(verb), Note: unNote(it.Note), Done: it.Done, Err: it.Err, Later: ran && it.Do == app.DoLater && !p.AtOnce}
			if lines := Lines(it.Links.Lines()); len(lines) > 0 {
=======
			u := UnItem{Path: it.Path, To: it.To, Name: it.Name, Verb: T(verb), Note: unNote(it.Note), Done: it.Done, Err: ErrorText(it.Err), Later: ran && it.Do == app.DoLater && !p.AtOnce}
			if lines := it.Links.Lines(); len(lines) > 0 {
>>>>>>> astra/fixes
				u.Note += "\n" + strings.Join(lines, "\n")
			}
			if it.Bytes > 0 {
				u.Size = sizePrefix + render.Size(it.Bytes)
			}
			if len(it.Drop) > 0 {
				u.Note = Tf("Takes out %s", strings.Join(it.Drop, ", "))
			}
			if it.Err != "" {
				pg.Failed++
			}
			st.Items = append(st.Items, u)
		}
		pg.Steps = append(pg.Steps, st)
	}
	if !ran {
		pg.Confirmation = uninstallConfirmation(p)
	}
	if ran {
		if pg.Failed > 0 {
			pg.Result = Tf("%d steps failed. RimArcho's data stays, so the uninstall can run again", pg.Failed)
		} else if p.AtOnce {
			pg.Result = T("Done. RimArcho's data and program are deleted")
		} else {
			pg.Result = Tf("Done. RimArcho deletes its data and the program once it has closed. Anything left is listed in %s", p.Log)
		}
	}
	return pg
}

func unNote(n string) string {
	if parts := strings.Split(n, "; "); len(parts) > 1 {
		for i, part := range parts {
			if parts[i] = unNote(part); i > 0 && parts[i] != part {
				parts[i] = Fragment(parts[i]) // mid-line (GitHub #78)
			}
		}
		return strings.Join(parts, T("; "))
	}
	if rest, ok := strings.CutPrefix(n, "includes the downloaded "); ok {
		return Tf("Includes the downloaded %s", rest)
	}
	if rest, ok := strings.CutPrefix(n, "keeps "); ok {
		return Tf("Keeps %s", rest)
	}
	return T(n)
}

// uninstallText says in one sentence what a step does with its answers.
func uninstallText(p *app.UninstallPlan, s *app.UninstallStep) string {
	n := map[string]int{}
	for _, it := range s.Items {
		n[it.Do]++
	}
	var parts []string
	add := func(do, f string, a ...any) {
		if n[do] == 0 {
			return
		}
		if strings.Contains(f, "%d") {
			a = append([]any{n[do]}, a...)
		}
		s := Tf(f, a...)
		if len(parts) > 0 {
			s = Fragment(s) // mid-line after "; " (GitHub #78)
		}
		parts = append(parts, s)
	}
	switch s.Key {
	case app.UnAccounts:
		if n["forget-agent-key"] > 0 {
			return T("Forgets account sessions first. External SteamCMD caches stay, and tools and data stay if this fails") + T("; ") + T("remove the Archo Agent API key from Windows Credential Manager")
		}
		return T("Forgets account sessions first. External SteamCMD caches stay, and tools and data stay if this fails")
	case app.UnTextures:
		add(app.DoDDS, "Delete recorded DDS in %d mod folders · original textures stay")
	case app.UnLinks:
		add(app.DoUnlink, "Delete %d links in the games' Mods folders · their targets stay")
		add(app.DoLeave, "%d same-named folders left alone")
	case app.UnModsConfig:
		add(app.DoClean, "Keep each game's current list (%d), without Archo Monitor and mods present only through a link. RimArcho's backups of the list and of mod options are deleted (the settings stay)")
		add(app.DoRestore, "put back the list from before RimArcho's last save (%d)")
	case app.UnLocked:
		add(app.DoTrash, "%d copies to the recycle bin")
		add(app.DoMove, "%d copies into %s's Mods folder, as ordinary mods", p.LockedTo)
	case app.UnMonitor:
		add(app.DoDelete, "Delete (%d versions)")
	case app.UnLooks:
		add(app.DoDelete, "Delete · the mods' own textures stay")
	case app.UnPacks:
		add(app.DoKeep, "Keep %d where they are")
		add(app.DoMove, "Keep %d: moved to the folder below")
		add(app.DoTrash, "%d to the recycle bin")
		add(app.DoDelete, "Delete %d unfinished packs")
	case app.UnSaves:
		add(app.DoKeep, "Keep %d save folders where they are")
		add(app.DoMove, "Keep %d save folders: moved to the folder below")
		add(app.DoTrash, "%d save folders to the recycle bin")
	case app.UnGames:
		add(app.DoKeep, "Keep %d game folders downloaded with SteamCMD")
		add(app.DoTrash, "%d downloaded game folders to the recycle bin")
	case app.UnSteamCMD:
		add(app.DoDelete, "Delete the SteamCMD RimArcho downloaded")
		add(app.DoLeave, "Contains mods downloaded with SteamCMD · left alone")
	case app.UnData:
		if p.AtOnce {
			add(app.DoLater, "Delete its database, settings and caches (%d folders)")
		} else {
			add(app.DoLater, "once RimArcho has closed, delete its database, settings and caches (%d folders)")
		}
		add(app.DoLeave, "%d folders kept")
	case app.UnSource:
		add(app.DoDelete, "Delete generated code (can be recreated)")
	case app.UnProgram:
		if p.AtOnce {
			add(app.DoLater, "delete the program")
		} else {
			add(app.DoLater, "once RimArcho has closed, delete the program")
		}
		add(app.DoLeave, "the program stays")
	}
	return strings.Join(parts, T("; "))
}
