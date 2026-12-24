package view

import (
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

func subscriptionReason(it app.TaskItem, full bool) string {
	kind := it.FailureKind
	if kind == "" && (strings.Contains(it.Why, "removed from the Workshop") || strings.Contains(it.Why, "no longer on the Workshop")) {
		kind = "missing"
	}
	if kind == "missing" {
		return T("removed from the Workshop (the author deleted it or made it private)")
	}
	if kind == "" && (it.Why == "the Steam client is offline" || strings.Contains(it.Why, "(code 3)")) {
		kind = "offline"
	}
	if kind == "account" && full {
		return T(app.WorkshopNeedsAccount)
	}
	if kind == "password" && full {
		return T(app.SteamPasswordRefused)
	}
	if kind == "password-untyped" && full {
		return T(app.SteamRefusedUntyped)
	}
	if kind == "offline" {
		if full {
			return T("Steam client offline. Restart Steam, then retry. SteamCMD signing in with the same account signs Steam out.")
		}
		return T("the Steam client is offline")
	}
	key := map[string]string{
		"permission": "access denied", "ownership": "account does not own this content",
		"disk": "not enough disk space or unable to write", "network": "connection failed or timed out",
		"crash": "SteamCMD exited before confirming the download", "password": "check the Steam password",
		"password-untyped": "Steam refused the sign-in before a password was typed",
		"guard":            "Steam Guard verification required", "login": "Steam login failed", "anonymous-login": "Steam login failed",
		"account": "needs a Steam account",
		"stalled": "Steam stopped downloading it (no progress for 2 minutes)", "slow": "Steam did not finish downloading it within 6 hours",
	}[kind]
	if key != "" {
		return T(key)
	}
	if strings.HasPrefix(it.Ref, "ws:") {
		// Steam's own reason (workshopresult.go) says more than "not confirmed"
		// and a running game is a reason the player can end
		if why := strings.TrimPrefix(it.Why, "failed: "); strings.HasPrefix(why, "Steam ") || strings.HasPrefix(why, "Game running") {
			return Text(why)
		}
		return T("download was not confirmed")
	}
	return Humanize(nil, strings.TrimPrefix(itemWhy(it), "failed: "))
}

func subscriptionTaskText(t *app.Task, r *TaskRow, c map[string]int, now time.Time) {
	names := make([]string, len(t.Items))
	for i, it := range t.Items {
		names[i] = it.Name
	}
	r.Title, r.Obj = Tf("Subscribe %s", TaskObj(names)), ""
	if t.State == app.TaskRunning {
		r.Line = Tf("Downloading %s", t.Phase)
		if strings.HasPrefix(t.Phase, "Steam is downloading ") {
			r.Line = taskPhase(t) // the Steam client's download after the subscription (11 §2.2)
		}
		if line := steamCMDLine(t, now); line != "" {
			r.Line = line // SteamCMD's step for the item (GitHub #75)
		}
		if t.Phase == "" {
			r.Line = T("Finishing the subscription")
		}
		r.Say = joinFacts(r.Count, r.Line)
		return
	}
	if !t.Ended() {
		return
	}
	r.Line = Tf("%d done · %d failed", c[app.ItemOK], c[app.ItemFail])
	var order, short []string
	groups := map[string]int{}
	for _, it := range t.Items {
		if it.State != app.ItemFail {
			continue
		}
		long := subscriptionReason(it, true)
		if groups[long] == 0 {
			order = append(order, long)
			short = append(short, subscriptionReason(it, false))
		}
		groups[long]++
	}
	var lines []string
	for _, reason := range order {
		if reason == T("removed from the Workshop (the author deleted it or made it private)") {
			lines = append(lines, Tf("%d mods removed from the Workshop (the author deleted or hid them)", groups[reason]))
		} else {
			lines = append(lines, Tf("%d mods: %s", groups[reason], Fragment(reason)))
		}
	}
	if len(short) > 0 {
		reasons := short[0]
		for _, reason := range short[1:] {
			reasons = Tf("%s · %s", reasons, reason)
		}
		r.Line = Tf("%s: %s", r.Line, Fragment(reasons))
	}
	if c[app.ItemSkip] > 0 {
		r.StateText = T("Cancelled")
		r.Line = Tf("%d completed · %d cancelled", c[app.ItemOK], c[app.ItemSkip])
		lines = append([]string{r.Line}, lines...)
	}
	r.Say = strings.Join(lines, "\n")
	if r.Say == "" {
		r.Say = r.Line
		// "Steam downloads it…", or what went into a list (11 §2.2)
		if t.Result != "" && t.Result != T("Subscription finished") {
			r.Say += "\n" + t.Result
		}
	}
}
