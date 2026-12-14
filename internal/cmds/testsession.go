package cmds

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// OwnerEnvVar names the process a resident session started from it ends with: archo mcp sets
// it for the jobs it starts (20 §2).
const OwnerEnvVar = "RIMARCHO_SESSION_OWNER"

func init() {
	sessionFlags := []Flag{
		{Name: "env", Value: "<name>", Help: "the Game Config (default: current)"},
		{Name: "idle", Value: "<duration>", Help: "end the session after this long without a run or query (default 30m)"},
		{Name: "visible", Help: "show the game's window (by default it runs on a hidden desktop)"},
		{Name: "owner", Value: "<pid>", Help: "end the session when this process exits"},
		{Name: "timeout", Value: "<duration>", Help: "the cold start's limit (default 10m)"},
	}
	register(&Command{Name: "test session start", Args: "[<plan>]", Summary: "start a 1.7 game for a plan and keep it at the main menu for later test runs (offline, hidden)", MaxArgs: 1,
		Flags: append(sessionFlags, Flag{Name: "json", Help: "print the session as JSON"}),
		Notes: []string{"Runs with `archo test run --resident` reuse the game. It ends when idle, on `archo test session stop`, when its owner exits, or when the game exits; a run whose Mod list or Mod files changed is refused."},
		Run:   testSessionStartCmd})
	register(&Command{Name: "test session serve", Args: "[<plan>]", Summary: "run a resident session's supervisor (test session start starts it)", MaxArgs: 1,
		Flags: sessionFlags, Hidden: true, Run: testSessionServeCmd})
	register(&Command{Name: "test session list", Summary: "list resident test sessions", MaxArgs: 0,
		Flags: []Flag{{Name: "json", Help: "print JSON"}}, Run: testSessionListCmd})
	register(&Command{Name: "test session stop", Summary: "stop a Game Config's resident session and its game", MaxArgs: 0,
		Flags: []Flag{{Name: "env", Value: "<name>", Help: "the Game Config (default: current)"}, {Name: "json", Help: "print JSON"}}, Run: testSessionStopCmd})
	register(&Command{Name: "test query", Args: "<" + strings.Join(app.ResidentQueries, "|") + ">", Summary: "read the resident game's state: program state and map, running Mods, defs per Mod, errors per Mod", MinArgs: 1, MaxArgs: 1,
		Flags: []Flag{{Name: "env", Value: "<name>", Help: "the Game Config (default: current)"}},
		Notes: []string{"Read only. Prints JSON."}, Run: testQueryCmd})
}

func residentOptions(c *Ctx, args *Args) (app.ResidentOptions, error) {
	o := app.ResidentOptions{Env: args.Str("env"), Visible: args.Bool("visible"), Idle: app.ResidentIdleDefault, Progress: c.progressCtx()}
	if len(args.Pos) > 0 {
		o.Plan = args.Pos[0]
	}
	for _, f := range []struct {
		name string
		dst  *time.Duration
	}{{"idle", &o.Idle}, {"timeout", &o.Timeout}} {
		if args.Bool(f.name) {
			d, err := time.ParseDuration(args.Str(f.name))
			if err != nil || d <= 0 {
				return o, &UsageError{Msg: fmt.Sprintf("--%s needs a positive duration, such as 30m", f.name)}
			}
			*f.dst = d
		}
	}
	owner := args.Str("owner")
	if owner == "" {
		owner = os.Getenv(OwnerEnvVar)
	}
	if owner != "" {
		n, err := strconv.Atoi(owner)
		if err != nil || n <= 0 {
			return o, &UsageError{Msg: "--owner needs a process ID"}
		}
		o.Owner = n
	}
	return o, nil
}

func testSessionStartCmd(c *Ctx, args *Args) (*render.Doc, error) {
	o, err := residentOptions(c, args)
	if err != nil {
		return nil, err
	}
	s, err := c.App.ResidentStart(c.Context, o, "")
	if err != nil {
		return nil, err
	}
	if s.State != "ready" {
		c.ExitCode = ExitError
	}
	return sessionDoc(args, "test session", []*app.ResidentSession{s})
}

func testSessionServeCmd(c *Ctx, args *Args) (*render.Doc, error) {
	o, err := residentOptions(c, args)
	if err != nil {
		return nil, err
	}
	if err := c.App.ResidentServe(c.Context, o); err != nil {
		return nil, err
	}
	return &render.Doc{Raw: "session ended\n"}, nil
}

func testSessionListCmd(c *Ctx, args *Args) (*render.Doc, error) {
	ss, err := c.App.ResidentSessions()
	if err != nil {
		return nil, err
	}
	return sessionDoc(args, "test sessions", ss)
}

func testSessionStopCmd(c *Ctx, args *Args) (*render.Doc, error) {
	s, err := c.App.ResidentStop(args.Str("env"))
	if err != nil {
		return nil, err
	}
	if s == nil {
		if args.Bool("json") {
			return &render.Doc{Raw: "{\"stopped\":false,\"note\":\"no live session\"}\n"}, nil
		}
		return &render.Doc{Raw: "no live resident session\n"}, nil
	}
	return sessionDoc(args, "test session stopped", []*app.ResidentSession{s})
}

func sessionDoc(args *Args, title string, ss []*app.ResidentSession) (*render.Doc, error) {
	if args.Bool("json") {
		if ss == nil {
			ss = []*app.ResidentSession{}
		}
		b, err := lineJSON(ss)
		return &render.Doc{Raw: string(b) + "\n"}, err
	}
	d, root := render.New(title)
	if len(ss) == 0 {
		root.Add("no resident sessions")
	}
	for _, s := range ss {
		n := root.Add(fmt.Sprintf("%s  %s  %s", s.Env, s.Plan, s.State))
		if s.EndReason != "" {
			n.KV("ended", s.EndReason)
		}
		if s.Error != "" {
			n.KV("error", s.Error)
		}
		if s.Alive {
			n.KV("game", fmt.Sprintf("process %d, %s, cold start %.0f s", s.GamePID, s.Window, s.ColdSeconds))
			n.KV("idle", fmt.Sprintf("%.0f s of %d s", s.IdleFor, s.IdleSeconds))
		}
		n.KV("mods", fmt.Sprint(len(s.List)))
		if len(s.Missing) > 0 {
			n.KV("missing", fmt.Sprint(len(s.Missing)))
		}
	}
	return d, nil
}

func testQueryCmd(c *Ctx, args *Args) (*render.Doc, error) {
	ans, err := c.App.ResidentQuery(c.Context, args.Str("env"), args.Pos[0])
	if err != nil {
		return nil, err
	}
	b, err := lineJSON(ans)
	return &render.Doc{Raw: string(b) + "\n"}, err
}
