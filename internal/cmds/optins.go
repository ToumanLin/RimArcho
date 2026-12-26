package cmds

import (
	"fmt"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// OptIn is a switch only the player turns on (16 §2.14, §2.15): the first-run guide asks it,
// and a player who installed RimArcho before it existed is asked once in the window's
// "not decided yet" popup. Label and Note are the guide's English words (the window
// translates them); Icon is the guide row's icon.
type OptIn struct {
	Key, Icon, Label, Note string
}

// OptIns lists every such switch, in the guide's order. A new opt-in feature is one line
// here (and its key in consents); TestRule16OptInsListed fails until it is.
var OptIns = []OptIn{
	{"network.fallback", "link", "Fallback network", "Backup route for GitHub, with diagnostics only on fallback. Also sends a daily usage count."},
	{"facts.share", "feedback", "Share public Mod facts", "Send public Workshop facts with a random install ID. Verified summaries can help RimSort/steamDB and RimArcho/translationDB."},
	{"network.research", "link", "Improve network stability", "Shares site names, app version, connection and download results and times, including SteamCMD. Tests GitGud. RimArcho and GitHub tests include region, provider and, if daily counts are on, installation ID. No IP kept."},
}

// optInsLater is the local day the player last pressed "later" (YYYY-MM-DD).
const optInsLater = "optins:later"

// OptInDecided says whether the player chose key: an explicit off, or on for the terms
// this version asks. Nothing stored (a setting never touched, which reads as its default)
// is undecided; so is an on for older terms (consents), which already reads as off.
func OptInDecided(a *app.App, key string) bool {
	v := a.Store.Meta("cfg:" + key)
	return v == "off" || v == consents[key].stored
}

// UndecidedOptIns are the opt-ins the player has not chosen yet, in OptIns order.
func UndecidedOptIns(a *app.App) []OptIn {
	var out []OptIn
	for _, o := range OptIns {
		if !OptInDecided(a, o.Key) {
			out = append(out, o)
		}
	}
	return out
}

// OptInsDue are the undecided opt-ins the window asks about now: none on the day the
// player last pressed "later".
func OptInsDue(a *app.App) []OptIn {
	if a.Store.Meta(optInsLater) == a.Now().Format("2006-01-02") {
		return nil
	}
	return UndecidedOptIns(a)
}

// OptInsLater is the popup's "later": ask again on a start after today.
func OptInsLater(a *app.App) error {
	return a.Store.SetMeta(optInsLater, a.Now().Format("2006-01-02"))
}

// SaveOptIns stores the popup's answer: each key in shown becomes decided, on when it is
// in on and off otherwise, all in one write. Keys outside OptIns are refused.
func SaveOptIns(a *app.App, shown, on []string) error {
	return saveOptIns(a, shown, on, "")
}
func saveOptIns(a *app.App, shown, on []string, beta string) error {
	known := map[string]bool{}
	for _, o := range OptIns {
		known[o.Key] = true
	}
	yes := map[string]bool{}
	for _, k := range on {
		yes[k] = true
	}
	var rows []string
	var args []any
	for _, k := range shown {
		if !known[k] {
			return fmt.Errorf("not an opt-in setting: %s", k)
		}
		v := "off"
		if yes[k] {
			v = "on"
		}
		rows = append(rows, "(?, ?)")
		args = append(args, "cfg:"+k, storedSetting(k, v))
		if k == "network.research" && (v == "off" || beta != "") {
			rows = append(rows, "(?, ?)")
			if beta == "" {
				beta = "off"
			}
			args = append(args, "cfg:network.beta", storedSetting("network.beta", beta))
		}
	}
	for k := range yes {
		if !known[k] {
			return fmt.Errorf("not an opt-in setting: %s", k)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	if _, err := a.Store.DB.Exec(`INSERT INTO meta(key, value) VALUES `+strings.Join(rows, ", ")+`
		ON CONFLICT(key) DO UPDATE SET value=CASE
		WHEN excluded.key='cfg:network.beta' AND excluded.value='off' AND meta.value IN ('on:2','off:2') THEN 'off:2'
		ELSE excluded.value END`, args...); err != nil {
		return err
	}
	a.ApplyNetwork()
	return nil
}

// undecidedStatus is `archo status`'s line for the opt-ins not chosen yet, or "".
func undecidedStatus(a *app.App) string {
	u := UndecidedOptIns(a)
	if len(u) == 0 {
		return ""
	}
	keys := make([]string, len(u))
	for i, o := range u {
		keys[i] = o.Key
	}
	return strings.Join(keys, ", ") + " (off until the player turns them on: archo config set <key> on|off)"
}
