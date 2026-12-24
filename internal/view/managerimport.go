package view

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
)

func init() {
	for _, key := range []string{"The managed folder overlaps %s", "The install folder overlaps %s", "%s already contains %s. Choose an empty install folder.", "Release is missing %s", "Release file changed while copying: %s", "Release entry is not a plain file or folder: %s", "Missing or unreadable Config/ModsConfig.xml: %s", "Unreadable Config/ModsConfig.xml: %s"} {
		interfaceFormats = append(interfaceFormats, interfaceFormatFor(key))
	}
}

// ManagerTags names the tags a migration makes for another manager's colour marks and
// ignored warnings (07 §6.4), in the player's language.
func ManagerTags() app.ManagerTagNames {
	return app.ManagerTagNamesIn(Lang())
}

// ManagerImportText is the preview and result of a player-data migration.
func ManagerImportText(r *app.RimCrowReport) string { return managerImportText(r, true) }

// ManagerImportPreviewText leaves profiles to the GUI checklist.
func ManagerImportPreviewText(r *app.RimCrowReport) string { return managerImportText(r, false) }

func managerImportText(r *app.RimCrowReport, profiles bool) string {
	lines := []string{
		Tf("Aliases: %d new · %d already present", r.AliasNew, r.AliasSame),
		Tf("Notes: %d new · %d already present", r.NoteNew, r.NoteSame),
		Tf("Tags: %d new · %d already present", r.TagNew, r.TagSame),
		Tf("%d tag colours", r.TagColors),
		Tf("Rules: %d new · %d already present · %d skipped", r.RuleNew, r.RuleSame, len(r.RulesSkipped)),
	}

	if r.NotesAndTags {
		rules := lines[4]
		lines = lines[1:4]
		// RimStack's notes carry categories that become top and bottom rules
		if r.RulesTotal > 0 {
			lines = append(lines, rules)
		}
	}
	if r.DB == "" {
		lines = lines[4:]
	} else {
		lines = append([]string{Tf("%d mods with data · %d matched · %d not matched", r.Records, r.ByPath+r.ByPackage, len(r.Unmapped))}, lines...)
	}

	for _, group := range []struct {
		name  string
		items []app.RCItem
	}{{"Conflicts (existing values kept)", r.Conflicts}, {"Not mapped", r.Unmapped}, {"Skipped rules", r.RulesSkipped}} {
		if len(group.items) == 0 {
			continue
		}
		lines = append(lines, T(group.name))
		for _, item := range group.items {

			reason := item.Reason
			if strings.Contains(reason, "lineages") {
				reason = "more than one installed Mod matches this packageId"
			}
			lines = append(lines, item.Key+": "+Text(reason))
		}
	}
	keys := make([]string, 0, len(r.NotMapped))
	for k := range r.NotMapped {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k == "profile source flags (use_workshop_mods/use_self_mods)" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: %d (%s)", T(k), r.NotMapped[k], T("no RimArcho equivalent")))
	}
	if r.RulesDisabled {
		lines = append(lines, T("Disabled RimCrow rules are skipped"))
	}
	if r.CrowDisabled > 0 || len(r.AboutDisabled) > 0 {
		lines = append(lines, Tf("%d folders have About.xml.disabled (%d disabled in RimCrow). Enable them in RimCrow, then scan again.", len(r.AboutDisabled), r.CrowDisabled))
	}
	if profiles {
		for _, p := range r.Profiles {
			lines = append(lines, fmt.Sprintf("%s  %s  %s  %s", p.Name, p.Game, p.UserData, ProfileStatus(p.Status)))
		}
	}
	if t := CrowFolderText(r); t != "" {
		lines = append(lines, t)
	}
	if len(r.Profiles) > 0 {
		lines = append(lines, T("Folders stay shared with RimCrow. Launching writes their Config and saves; deleting the profile in RimCrow deletes its saves."), T("Profile source flags are not imported; list entries decide what loads. Check unresolved mods and which copies are selected."))
	}
	return strings.Join(lines, "\n")
}

// CrowFolderText says what a RimCrow import did with RimCrow's own Mod folder (03 §6.4);
// "" when there was nothing to do.
func CrowFolderText(r *app.RimCrowReport) string {
	switch {
	case r.ModFolder == "":
		return ""
	case r.ModFolderAdded != "":
		return Tf("RimCrow's mod folder is now a mod folder: %s", r.ModFolder)
	case r.ModFolderSkipped != "":
		return Tf("RimCrow's mod folder %s was not added: %s", r.ModFolder, Fragment(Text(r.ModFolderSkipped)))
	case r.DryRun:
		return Tf("RimCrow's mod folder %s becomes a mod folder", r.ModFolder)
	}
	return ""
}

// ProfileStatus translates the stable status and leaves diagnostic paths intact.
func ProfileStatus(status string) string {
	if strings.HasPrefix(status, "skipped: ") {
		return Tf("Skipped: %s", Fragment(Text(strings.TrimPrefix(status, "skipped: "))))
	}
	if strings.HasPrefix(status, "incomplete: ") {
		return Tf("Incomplete: %s", Fragment(Text(strings.TrimPrefix(status, "incomplete: "))))
	}
	return Text(status)
}
