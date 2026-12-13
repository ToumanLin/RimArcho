package view

import "github.com/ToumanLin/RimArcho/internal/app"

// Removing an environment (16 §2.14): the dry run says what goes and what stays, then one
// confirmation removes it.

// EnvRemovalTitle is the confirmation's title.
func EnvRemovalTitle(r *app.EnvRemoval) string { return Tf("Remove game config %s", r.Env.Name) }

// EnvRemovalLines says what removing the environment forgets and what stays.
func EnvRemovalLines(r *app.EnvRemoval) []string {
	out := []string{Tf("RimArcho forgets this game config's %d launch records, settings and finding ignores; lists stay", r.Launches)}
	if r.LastSibling {
		out = append(out, Tf("This is the last game config using this folder: its records and %d mod library records are removed", r.Mods))
	} else {
		out = append(out, T("Other game configs use this game folder: its mod library and analysis stay"))
	}
	out = append(out, T("No files are deleted: game, mods, saves and user data stay"))

	if r.Current {
		if r.Next != "" {
			out = append(out, Tf("Then %s is in use", r.Next))
		} else {
			out = append(out, T("No game config is left"))
		}
	}
	return out
}
