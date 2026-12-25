package cmds

import (
	"fmt"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
)

func init() {
	register(&Command{Name: "mod-settings record", Args: "",
		Summary: "record every Mod's settings window in one test run, with Archo Monitor; by default only the windows without a record or from before their Mod's update",
		MaxArgs: 0, Run: modSettingsRecordCmd,
		Flags: []Flag{
			{Name: "all", Help: "record every window again"},
			{Name: "last", Help: "show the last recording instead of making one"},
			{Name: "timeout", Value: "<duration>", Help: "the most one start of the game may take (default 1h)"},
			{Name: "json", Help: "print the result as JSON"},
		}})
}

func modSettingsRecordCmd(c *Ctx, a *Args) (*render.Doc, error) {
	var r *app.RecordResult
	var stopped error
	if a.Bool("last") {
		e, err := c.App.Env()
		if err != nil {
			return nil, err
		}
		if r = c.App.LastRecording(e.ID); r == nil {
			return nil, &UsageError{Msg: "no recording of settings windows yet for " + e.Name + ": archo mod-settings record"}
		}
	} else {
		o := app.RecordOptions{All: a.Bool("all"), Progress: c.progressCtx()}
		if p := o.Progress; p != nil {
			// the window's page and task follow these (app.ChildRecord)
			o.Step = func(s app.RecordStep) { p(app.RecordStepLine(s)) }
		}
		if a.Bool("timeout") {
			d, err := time.ParseDuration(a.Str("timeout"))
			if err != nil || d <= 0 {
				return nil, &UsageError{Msg: "--timeout needs a positive duration, such as 90m"}
			}
			o.Timeout = d
		}
		if r, stopped = c.App.RecordSettings(app.StopOnStdin(c.Context), o); r == nil {
			return nil, stopped
		}
	}
	if a.Bool("json") {
		j := *r
		j.Checked = nil // the list's packages: RimArcho's own bookkeeping
		b, err := lineJSON(&j)
		if err == nil {
			err = stopped
		}
		return &render.Doc{Raw: string(b) + "\n"}, err
	}
	return recordDoc(r), stopped
}

func recordDoc(r *app.RecordResult) *render.Doc {
	d, root := render.New(fmt.Sprintf("settings windows: %d recorded  env:%s", r.Windows, r.Env))
	root.KV("when", r.At.Format("2006-01-02 15:04"))
	root.KV("took", fmt.Sprintf("%.0f s: %.0f s to the main menu, %.2f s a window", r.TotalSeconds, r.LoadSeconds, r.WindowSeconds))
	if r.Starts > 1 {
		root.KV("game starts", fmt.Sprint(r.Starts))
	}
	if r.Left > 0 {
		root.KV("not tried", render.Plural(r.Left, "window"))
	}
	if len(r.Skipped) > 0 {
		s := root.Section(fmt.Sprintf("left out (%d)", len(r.Skipped)))
		for _, x := range r.Skipped {
			s.Add(fmt.Sprintf("%s (%s, %s): %s", x.Name, x.PackageID, x.Class, recordSkipText(x)))
		}
	}
	if len(r.SteamRefused) > 0 {
		root.KV("asked for Steam, which this run refuses, so their windows may differ", strings.Join(r.SteamRefused, ", "))
	}
	root.KV("run dir", r.RunDir)
	d.AddNext("archo mod-settings")
	return d
}

func recordSkipText(s app.RecordSkip) string {
	switch s.Why {
	case app.SkipHung:
		return "the game stopped answering with it open"
	case app.SkipCrashed:
		return "the game ended with it open"
	case app.SkipError:
		return "it failed to open: " + s.Text
	}
	return "it showed nothing"
}
