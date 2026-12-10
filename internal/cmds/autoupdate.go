package cmds

import (
	"fmt"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// Shared by CLI status/data output and MCP's status command; no network or secrets.
func automaticStatus(c *Ctx, root *render.Node) {
	var pending, interrupted []string
	var last time.Time
	for _, kind := range app.AutomaticKinds {
		if kind == "session" && c.App.Store.Meta("account:loverslab:enabled") != "true" {
			continue
		}
		s := c.App.AutomaticStatus(kind)
		if s.Checked.After(last) {
			last = s.Checked
		}
		if s.State == "check interrupted" {
			// its window closed or was killed mid-check over 30 minutes ago; it runs again
			// when due (16 §2.16)
			interrupted = append(interrupted, automaticNames[kind]+" check interrupted")
		}
		if kind == "self" {
			// worked out against the running version: a record from before an update is stale
			if r := c.App.SelfUpdatePending(); r != nil {
				line := "RimArcho " + r.Version + " available"
				if source := c.App.SelfUpdateInfo().Source; source != "" {
					line += " (" + source + ")"
				}
				pending = append(pending, line)
			}
			continue
		}
		if s.Pending <= 0 {
			continue
		}
		switch kind {
		case "mods", "tools":
			name := strings.TrimSuffix(kind, "s") + " update"
			if s.Pending != 1 {
				name += "s"
			}
			pending = append(pending, fmt.Sprintf("%d %s waiting", s.Pending, name))
		case "session":
			message := "LoversLab needs login"
			if s.State == "session expires soon" {
				message = "LoversLab login expires soon"
			}
			pending = append(pending, message)
		}
	}
	value := Setting(c.App, "updates.auto") + "; "
	if len(pending) > 0 {
		value += strings.Join(pending, "; ")
	} else {
		value += "nothing waiting"
	}
	if !last.IsZero() {
		if len(pending) == 0 {
			value += " (last " + last.In(c.App.Loc).Format("01-02 15:04") + ")"
		}
	} else if len(pending) == 0 {
		value += " (not checked yet)"
	}
	if len(interrupted) > 0 {
		value += "; " + strings.Join(interrupted, "; ")
	}
	root.KV("automatic checks", value)
}

// automaticNames name the automatic checks in `archo status` (English, as the CLI is).
var automaticNames = map[string]string{"session": "LoversLab login", "mods": "Mod update", "tools": "tool update", "data": "community data", "self": "RimArcho update"}
