package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.6 "Textures": the build page's selector has eight choices, in order: no conversion
// (the default, value 0), pre-convert at full size (100), then slim to 80, 75, 60, 50, 40
// and 25%. Not parallel: the interface language is the process's.
func TestRule1625PackTextureChoices(t *testing.T) {
	SetLang("en")
	var got []string
	for _, c := range PackTextureChoices() {
		got = append(got, itoaRule1625(c.Value)+"="+c.Label)
	}
	want := "0=Off · copy the PNGs,100=Pre-convert (full size),80=Slim to 80%,75=Slim to 75%,60=Slim to 60%,50=Slim to 50%,40=Slim to 40%,25=Slim to 25%"
	if strings.Join(got, ",") != want {
		t.Fatalf("texture choices\n got %s\nwant %s", strings.Join(got, ","), want)
	}
}

// 16 §2.5 "History": a step's text is derived from the lists before and after it: one change
// names the Mod and what happened to it (enabled at a position, disabled, moved to a
// position, switched copy); several changes give the edit's name and how many.
func TestRule1625StepTextFromChanges(t *testing.T) {
	SetLang("en")
	st := &app.LoadoutState{}
	h := loadout.Entry{Missing: "Harmony"}
	for _, c := range []struct {
		step app.HistoryStep
		want string
	}{
		{app.HistoryStep{Op: "enable", Changes: []loadout.Change{{Kind: loadout.Added, Entry: h, To: 2}}}, "Enabled Harmony · position 2"},
		{app.HistoryStep{Op: "disable", Changes: []loadout.Change{{Kind: loadout.Removed, Entry: h}}}, "Disabled Harmony"},
		{app.HistoryStep{Op: "move", Changes: []loadout.Change{{Kind: loadout.Moved, Entry: h, To: 7}}}, "Moved Harmony to 7"},
		{app.HistoryStep{Op: "swap", Changes: []loadout.Change{{Kind: loadout.Replaced, Entry: h}}}, "Switched to Harmony"},
		{app.HistoryStep{Op: "sort", Changes: []loadout.Change{{Kind: loadout.Moved, Entry: h}, {Kind: loadout.Moved, Entry: h}}}, "sort · 2 changes"},
		{app.HistoryStep{Op: "checkout", Changes: []loadout.Change{{Kind: loadout.Added, Entry: h}, {Kind: loadout.Removed, Entry: h}}}, "Back to an older version · 2 changes"},
	} {
		if got := StepText(st, c.step); got != c.want {
			t.Errorf("StepText(%s) = %q, want %q", c.step.Op, got, c.want)
		}
	}
}

// 16 §2.8: the Game Config pickers' rows are sorted by name, show "RimWorld <major.minor>"
// as the installation, and mark the current config.
func TestRule1625EnvironmentRowsByName(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	game := e.OtherGame("other", "1.5.4409 rev1118")
	e.MustRun("env", "add", "alpha", "--game", game)
	main, err := e.App.Store.EnvByName("main")
	if err != nil || main == nil {
		t.Fatalf("main: %v", err)
	}
	rows := EnvironmentRows(e.App, main.ID)
	var got []string
	for _, r := range rows {
		got = append(got, r.Name+"|"+r.Installation+"|"+map[bool]string{true: "current"}[r.Current])
	}
	if want := "alpha|RimWorld 1.5|,main|RimWorld 1.6|current"; strings.Join(got, ",") != want {
		t.Fatalf("rows\n got %s\nwant %s", strings.Join(got, ","), want)
	}
}

func itoaRule1625(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
