package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// A resubscribe of two copies previews each copy once, without a "would resubscribe 1
// Workshop item" line per copy: the title says what it does (VM round 1.1.9 V3).
func TestResubscribePreviewHeadOnce(t *testing.T) {
	t.Parallel()
	e := libEnv(t)
	p := libPage(t, e, "")
	refs := []string{libRow(t, p, "Idle").Insts[0].Ref, libRow(t, p, "Lockable").Insts[0].Ref}
	for _, kind := range []string{view.LibResub, view.LibUnsub} {
		pv, err := view.LibPreview(e.App, kind, refs)
		if err != nil || !pv.Apply {
			t.Fatalf("%s: %+v %v", kind, pv, err)
		}
		text := strings.Join(pv.Lines, "\n")
		if strings.Contains(text, "Workshop item") || strings.Contains(text, "dry run") || !strings.Contains(text, "Idle") || !strings.Contains(text, "Lockable") {
			t.Fatalf("%s preview:\n%s", kind, text)
		}
	}
}

// A background task's failure reason, Can it run's refused resubscribe and a pack that could
// not be put in place read in the interface language, names and paths verbatim. Not
// parallel: it sets the interface language.
func TestResubscribeAndTrashReasonsZh(t *testing.T) {
	defer view.SetLang("en")
	for _, s := range []string{
		"Steam refused to subscribe again; access denied by Steam: the author may have removed it from the Workshop or made it private; the previous copy is in the recycle bin; restore it from the recycle bin to keep using it",
		"Steam did not subscribe it again; the Steam client is offline; Steam deleted the previous copy",
		"Steam denied this item's last download (the author may have removed it or made it private); RimArcho did not unsubscribe it, so your copy stays",
		"Steam refused to subscribe to Gone Mod again",
		"Steam did not confirm it (failed:15)",
		"not trashable: Gone Mod is a subscribed, loadable mod; unsubscribe it in Steam instead",
		"not trashable: Gone Mod is in src:game-1; RimArcho only moves copies in registered Mods/, SteamCMD or extra folders, and hidden or unsubscribed workshop folders, to the recycle bin",
		"Gone Mod is no longer on disk",
		`could not move the new pack into D:\Packs\Mine: another program (often an antivirus or the search indexer) still holds a file in it; try again in a moment`,
	} {
		view.SetLang("zh")
		got := view.Humanize(nil, s)
		view.SetLang("en")
		if got == s || strings.Contains(got, "Steam did") || strings.Contains(got, "recycle") || strings.Contains(got, "not trashable") || strings.Contains(got, "could not") {
			t.Errorf("zh %q\n   = %q", s, got)
		}
		for _, verbatim := range []string{"Gone Mod", "failed:15", "game-1", `D:\Packs\Mine`} {
			if strings.Contains(s, verbatim) && !strings.Contains(got, verbatim) {
				t.Errorf("zh %q lost %q: %q", s, verbatim, got)
			}
		}
	}
}

// A joined reason whose last part is a whole-line format is split first: each part is
// translated, not the whole taken as one name. Not parallel: it sets the interface language.
func TestJoinedReasonSplitBeforeWholeLine(t *testing.T) {
	defer view.SetLang("en")
	view.SetLang("zh")
	got := view.Text("the Steam client is offline; Gone Mod is no longer on disk")
	if strings.Contains(got, "offline") || strings.Contains(got, "no longer") || !strings.Contains(got, "Gone Mod") {
		t.Fatalf("zh: %q", got)
	}
}
