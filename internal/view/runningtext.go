package view

import "regexp"

// runningFormats are the app's refusals that name a running game (app.RunningGame.Describe)
// inside a sentence of their own. The window shows them as error text; registered here, the
// frame and the game it names are said in the interface language (VM round 119-rest: the
// uninstall refusal read "a game is running: installation … running, Game Config unknown
// (pid 4080); close it first" behind its Chinese frame).
var runningFormats = []string{
	"a game is already running: %s; only one game runs at a time, close it first", // launch, after "launch blocked: "
	"a game is running: %s; close it first",                                       // uninstall, textures
	"a game is running: %s; close it first (it may be reading the textures)",
	"the game is running (%s): close it first; a running game keeps its settings and writes them back",
	"the game is running: %s", // saves
	// the same refusals with only the process number
	"a game is running (pid %d); close it before changing directories",
	"the game at the new location is running (pid %d); close it before changing directories",
	"a game is running (pid %d); close it before moving directories",
	"env:%s's game is running (pid %d); close it before adding Mods/ links",
	"env:%s's game is running (pid %d); close it before removing the Game Config",
	"the game is running (pid %d): Steam would delete folders it has loaded; close it first",
}

func init() {
	for _, key := range runningFormats {
		interfaceFormats = append(interfaceFormats, interfaceFormatFor(key))
	}
}

var (
	runUnknownRe = regexp.MustCompile(`^installation "(.+)" running, Game Config unknown \(pid (\d+)\)$`)
	runKnownRe   = regexp.MustCompile(`^Game Config (.+?) is running (.+) \(pid (\d+)(?:, since (\d{1,2}:\d\d))?\)$`)
	runPlanRe    = regexp.MustCompile(`^plan:(.+?)( \(last saved\))?$`)
	runPackRe    = regexp.MustCompile(`^pack (.+?)( \(from the launch records\))?$`)
	runDataRe    = regexp.MustCompile(`^data folder "(.+)"$`)
)

// busyRunRe is app.ErrBusy's text while a test run in another process holds the list. The lock's
// name and the process stay with the command line and AI clients.
var busyRunRe = regexp.MustCompile(`^busy: a test run of (?:plan:)?(.+) \(Game Config (.+)\) \(process \d+\) has been running since [\d:]+(?: and ends by (\d+:\d\d)(?::\d\d)? at the latest)?; this call needs the launch lock it holds, so try again then$`)

const busyNoHolder = "busy: another launch, list edit or credit replacement is running in another RimArcho process; try again in a moment"

// BusyText is a launch lock refusal (app.ErrBusy) as the window says it, and whether s is
// one. The window's two ways for a call's error (reply.go, environment.go) use it, so every
// page's own handler shows it in the interface language.
func BusyText(s string) (string, bool) {
	if s == busyNoHolder {
		return T("Another RimArcho process is changing the list or starting the game. Try again in a moment."), true
	}
	m := busyRunRe.FindStringSubmatch(s)
	if m == nil {
		return s, false
	}
	if m[3] == "" {
		return Tf("A test run of list %s (Game Config %s) is still going. Try again when it ends.", m[1], m[2]), true
	}
	return Tf("A test run of list %s (Game Config %s) is still going, until %s at the latest. Try again when it ends.", m[1], m[2], m[3]), true
}

// runningText is app.RunningGame.Describe's text in the interface language, and whether s
// is one. A folder it names keeps its double quotes: the window marks and copies the folder
// alone (16 §2.1).
func runningText(s string) (string, bool) {
	if m := runUnknownRe.FindStringSubmatch(s); m != nil {
		return Tf(`installation "%s" running, Game Config unknown (pid %s)`, m[1], m[2]), true
	}
	m := runKnownRe.FindStringSubmatch(s)
	if m == nil {
		return s, false
	}
	what := m[2]
	switch {
	case what == "its list":
		what = T("its list")
	case what == "a test run":
		what = T("a test run")
	case runPlanRe.MatchString(what):
		p := runPlanRe.FindStringSubmatch(what)
		if p[2] != "" {
			what = Tf("list %s (last saved)", p[1])
		} else {
			what = Tf("List %s", p[1])
		}
	case runPackRe.MatchString(what):
		p := runPackRe.FindStringSubmatch(what)
		if p[2] != "" {
			what = Tf("pack %s (from the launch records)", p[1])
		} else {
			what = Tf("pack %s", p[1])
		}
	case runDataRe.MatchString(what):
		what = Tf(`data folder "%s"`, runDataRe.FindStringSubmatch(what)[1])
	default:
		return s, false
	}
	if m[4] != "" {
		return Tf("Game Config %s is running %s (pid %s, since %s)", m[1], what, m[3], m[4]), true
	}
	return Tf("Game Config %s is running %s (pid %s)", m[1], what, m[3]), true
}
