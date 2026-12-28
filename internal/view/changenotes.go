package view

import (
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/bbcode"
)

// ChangeNotes is an update's notes as the windows draw them (16 §2.9): each entry's
// BBCode already parsed into the safe blocks the description uses (16 §4.3 item 5).
type ChangeNotes struct {
	Source  string            `json:"source,omitempty"`
	From    string            `json:"from,omitempty"` // "Workshop change notes", "GitHub releases", "Changelog.md in the mod"
	Entries []ChangeNoteEntry `json:"entries,omitempty"`
	// Older: entries beyond the ones listed (the window words them with its own count);
	// More: the rest of the muted line ("3 updates without notes").
	Older int      `json:"older,omitempty"`
	More  []string `json:"more,omitempty"`
	// Latest: the update's range is unknown, so this is the newest entry.
	Latest bool `json:"latest,omitempty"`
	// Read: when the source was read ("read Dec 2"); "" for a file.
	Read string `json:"read,omitempty"`
	// State: "" read; "not cached" (ask again with fetch after the cursor rests); "offline";
	// or why it failed. Say is its sentence for the player.
	State string `json:"state,omitempty"`
	Say   string `json:"say,omitempty"`
	Link  string `json:"link,omitempty"`
	// Commits: the entries are commit subjects (one line each, no text).
	Commits bool `json:"commits,omitempty"`
}

type ChangeNoteEntry struct {
	Date   string         `json:"date,omitempty"`
	Title  string         `json:"title,omitempty"`
	Blocks []bbcode.Block `json:"blocks,omitempty"`
	URL    string         `json:"url,omitempty"`
}

// The reasons a change notes read fails (app/changenotes_*.go): translated with their data
// (a status, a host, an error) kept as it is.
func init() {
	for _, key := range []string{"Steam unreachable: %s", "unexpected answer from Steam: %s",
		"unexpected answer from GitHub: %s", "unexpected answer from GitLab: %s", "Steam answered %s",
		"%s unreachable: %s", "%s answered %s"} {
		interfaceFormats = append(interfaceFormats, interfaceFormatFor(key))
	}
}

// BuildChangeNotes words n for the windows.
func BuildChangeNotes(a *app.App, n *app.ChangeNotes) *ChangeNotes {
	tx := changeText(a)
	out := &ChangeNotes{Source: n.Source, Latest: n.Latest, State: n.State, Link: n.Link, Commits: n.Kind == "commits"}
	switch n.Source {
	case "workshop":
		out.From = T("Workshop change notes")
	case "github", "gitlab":
		name := map[string]string{"github": "GitHub", "gitlab": "GitLab"}[n.Source]
		out.From = Tf("%s releases", name)
		if n.Kind == "commits" {
			out.From = Tf("%s commits", name)
		}
	case "file":
		out.From = Tf("%s in the mod", n.File)
	}
	for _, e := range n.Entries {
		x := ChangeNoteEntry{Title: e.Title, URL: e.URL, Blocks: descriptionBlocks(e.Text)}
		if e.Time != 0 {
			x.Date = tx.Date(time.Unix(e.Time, 0))
		}
		out.Entries = append(out.Entries, x)
	}
	out.Older = n.Older
	switch {
	case n.Silent == 1:
		out.More = append(out.More, T("1 update without notes"))
	case n.Silent > 1:
		out.More = append(out.More, Tf("%d updates without notes", n.Silent))
	}
	if n.Fetched != 0 {
		out.Read = Tf("Read %s", tx.Date(time.Unix(n.Fetched, 0)))
	}
	switch {
	case n.State == "":
		if len(n.Entries) == 0 && n.Source != "" {
			out.Say = T("The author wrote no notes for this update")
		}
	case n.State == app.NotesNotCached:
		out.Say = T("Reading the notes…")
	case n.State == app.NotesNoRange:
		out.Say = T("Which commits this update brought is not known")
	case n.State == "offline":
		out.Say = T("Offline · notes not read (workshop.fetch is off)")
	default:
		out.Say = Tf("Couldn't read the notes: %s", steamText(n.State)) // a cooldown's time, a status (11 §2.1)
	}
	if n.Source == "" && n.State == "" {
		out.Say = ""
	}
	return out
}
