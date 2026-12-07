package cli

import (
	"errors"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/l10ndata"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 04 §4: the open-failure message box follows the Windows display language (ARCHO_LANG
// overrides it), whatever interface language was selected before the failure.
func TestRule04OpenFailureBoxIgnoresSelectedLanguage(t *testing.T) {
	old := showOpenError
	defer func() { showOpenError = old; view.SetLang("en") }()
	var text string
	showOpenError = func(_, te string) { text = te }
	failure := errors.New("synthetic open failure")
	in := func(lang string) string {
		view.SetLang(lang)
		return view.Tf("RimArcho could not open its database:\n%s", failure.Error())
	}

	t.Setenv("ARCHO_LANG", "")
	other := "zh"
	if l10ndata.ResolveLang("auto") == "zh" {
		other = "en"
	}
	want, selected := in("auto"), in(other)
	if want == selected {
		t.Fatalf("the system language and %s read the same: %q", other, want)
	}
	view.SetLang(other) // as if ui.lang had been applied before the failure
	(&upgradeReport{window: true}).openFailed(failure)
	if text != want {
		t.Fatalf("message box %q, want the system language's %q", text, want)
	}

	t.Setenv("ARCHO_LANG", "ja")
	want = in("auto")
	view.SetLang("en")
	(&upgradeReport{window: true}).openFailed(failure)
	if text != want || text == "RimArcho could not open its database:\n"+failure.Error() {
		t.Fatalf("ARCHO_LANG=ja: %q, want %q", text, want)
	}
}
