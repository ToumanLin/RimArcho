package app

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// 09 §2: launch arguments containing spaces or tabs are displayed in double quotes; others
// are shown as they are.
func TestRule09LaunchArgsQuotedForDisplay(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Games\Rim World\RimWorldWin64.exe`: `"C:\Games\Rim World\RimWorldWin64.exe"`,
		"a\tb":                                 "\"a\tb\"",
		"-applaunch":                           "-applaunch",
	} {
		if got := quoteArg(in); got != want {
			t.Errorf("quoteArg(%q) = %q, want %q", in, got, want)
		}
	}
	p := &LaunchPlan{Exe: `C:\Steam\steam.exe`, Args: []string{"-applaunch", "294100", `-savedatafolder=D:\My Saves`}}
	if got := p.Command(); got != `C:\Steam\steam.exe -applaunch 294100 "-savedatafolder=D:\My Saves"` {
		t.Errorf("command line %q", got)
	}
}

// 09 §2: extra launch arguments that set -logfile or -savedatafolder (separate, `=`, quoted
// or mixed-case forms) are refused; the -savedatafolder refusal gives
// `archo env set <name> --user-data <dir>`; other arguments pass.
func TestRule09ManagedLaunchArgsRefused(t *testing.T) {
	for _, argv := range [][]string{
		{"-logfile", "x.log"}, {"-LogFile=x.log"}, {`"-logfile"`, "x"},
		{"-savedatafolder", "D:/s"}, {"-SaveDataFolder=D:/s"}, {`'-savedatafolder=D:/s'`},
	} {
		err := checkLaunchArgv("main", argv)
		if err == nil {
			t.Errorf("%q: accepted, want refused", argv)
			continue
		}
		if strings.Contains(strings.ToLower(argv[0]), "savedatafolder") && !strings.Contains(err.Error(), "archo env set main --user-data <dir>") {
			t.Errorf("%q: refusal %q gives no env set command", argv, err)
		}
	}
	if err := checkLaunchArgv("main", []string{"-popupwindow", "-logfilex"}); err != nil {
		t.Errorf("ordinary arguments refused: %v", err)
	}
}

// 09 §3 Link names: a deployed Instance's link is `_Archo_<source label>_<directory name>`
// with `/`, `\` and `:` replaced by `_`; the `_Archo_` prefix is matched case-insensitively.
func TestRule09LinkNames(t *testing.T) {
	m := &store.Mod{Kind: source.SteamCMD, SourceLabel: `steam/cmd:x`, Rel: `a\b:c`}
	if got := DeployName(m); got != "_Archo_steam_cmd_x_a_b_c" {
		t.Errorf("DeployName = %q", got)
	}
	for name, want := range map[string]bool{"_Archo_x": true, "_ARCHO_x": true, "_archo_x": true, "Archo_x": false, "!ArchoPack_x": false} {
		if managedLink(name) != want || source.DeployLink(name) != want {
			t.Errorf("%q managed = %v/%v, want %v", name, managedLink(name), source.DeployLink(name), want)
		}
	}
}
