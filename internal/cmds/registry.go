// Package cmds is the single command set behind every surface (13 §1.1): argument parsing,
// execution against internal/app, and outline text output. CLI (and later MCP and the TUI
// command line) only translate their input into Execute calls.
package cmds

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// Flag describes one --flag.
type Flag struct {
	Name  string
	Value string // placeholder if the flag takes a value; "" for booleans
	Multi bool   // may repeat
	Help  string
}

// Command is one entry of the command table (13 §4.2).
type Command struct {
	Name    string // words, e.g. "env list"
	Args    string // positional usage, e.g. "<ref>"
	Summary string
	Flags   []Flag
	MinArgs int
	MaxArgs int // -1 = unbounded
	// Moved is added to the error of arguments the command does not take: where a use it
	// once had is now.
	Moved string
	// Notes are more lines for `--help`.
	Notes []string
	// Hidden: archo starts it itself (a resident session's supervisor); `archo help` does
	// not list it, though it runs and has its own --help.
	Hidden bool
	Run    func(c *Ctx, a *Args) (*render.Doc, error)
}

// Usage renders the command's one-line usage.
func (c *Command) Usage() string {
	s := "archo " + c.Name
	if c.Args != "" {
		s += " " + c.Args
	}
	for _, f := range c.Flags {
		if f.Value != "" {
			s += fmt.Sprintf(" [--%s %s]", f.Name, f.Value)
		} else {
			s += fmt.Sprintf(" [--%s]", f.Name)
		}
	}
	return s
}

// Ctx is passed to every command.
type Ctx struct {
	App     *app.App
	Context context.Context
	// ExitCode reports an unsuccessful outcome with normal command output.
	ExitCode int

	st     *app.LoadoutState
	stErr  error
	stDone bool
	// logPending: the log was attributed while the analysis was still computing.
	logPending bool
}

// Loadout returns the workspace, loaded once per command (nil if unavailable).
func (c *Ctx) Loadout() *app.LoadoutState {
	if !c.stDone {
		c.st, c.stErr = c.App.Loadout()
		c.stDone = true
	}
	return c.st
}

// Args are parsed positional arguments and flags.
type Args struct {
	Pos   []string
	flags map[string][]string
}

// Bool reports whether a boolean flag was given.
func (a *Args) Bool(name string) bool { _, ok := a.flags[name]; return ok }

// Str returns a flag's last value ("" if absent).
func (a *Args) Str(name string) string {
	v := a.flags[name]
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

// List returns all values of a repeatable flag.
func (a *Args) List(name string) []string { return a.flags[name] }

var registry []*Command

func register(c *Command) { registry = append(registry, c) }

// order is the documented command order (13 §4.2); registration order depends on file names.
var commandOrder = []string{"env list", "env detect", "env add", "env set", "env use", "env rebind", "env remove", "scan", "status", "list", "find",
	"mod", "mod-settings", "describe", "def", "patches", "harmony", "why", "log", "problems", "problems show", "problems ignore", "problems unignore", "files search", "source", "source search", "analyze", "changes", "library", "library remove-from-plans", "library move-to-locked", "library sync-update", "enable", "disable", "move", "swap", "sort", "undo", "redo", "save", "loadout log", "loadout diff",
	"loadout checkout", "loadout ignore-external", "loadout complete-dependencies", "loadout replace-recommended", "loadout use-installed", "loadout export", "loadout import", "plan list", "plan new", "plan use", "plan rename", "plan remove", "plan cost", "group list", "group new", "group put", "group out", "group rename", "group lock", "group unlock", "group sort", "group remove", "group topics", "stage list", "stage add", "stage drop", "stage restore", "pin", "copy-local", "import rimcrow", "import rimstack", "alias", "note", "tag", "rule add", "rule edit", "rule list", "rule remove", "launch", "ops", "test run", "identity", "identity list", "identity why", "identity resolve", "lineage split", "lineage merge", "gc", "feedback", "config get", "config set", "agent status", "agent install", "agent key", "agent run", "agent remove", "guide", "mcp", "mcp config", "gui", "version", "uninstall"}

// Commands returns the command table in documented order, without the commands of a feature
// this build leaves out (featureOff).
func Commands() []*Command {
	all := allCommands()
	out := all[:0:0]
	for _, c := range all {
		if !featureOff(c.Name) {
			out = append(out, c)
		}
	}
	return out
}

// allCommands is every registered command in documented order, including those featureOff
// hides; the specifications document them all.
func allCommands() []*Command {
	out := make([]*Command, 0, len(registry))
	for _, n := range commandOrder {
		for _, c := range registry {
			if c.Name == n {
				out = append(out, c)
			}
		}
	}
	for _, c := range registry {
		if !slices.Contains(commandOrder, c.Name) {
			out = append(out, c)
		}
	}
	return out
}

// lookup finds the command with the longest name matching the leading words.
func lookup(words []string) (*Command, []string) {
	var best *Command
	bestN := 0
	for _, c := range registry {
		parts := strings.Fields(c.Name)
		if len(parts) > len(words) || len(parts) <= bestN || featureOff(c.Name) {
			continue
		}
		ok := true
		for i, p := range parts {
			if words[i] != p {
				ok = false
				break
			}
		}
		if ok {
			best, bestN = c, len(parts)
		}
	}
	if best == nil {
		return nil, words
	}
	return best, words[bestN:]
}

// Find is the command the leading words name (the longest match) and the words after its
// name; nil when they name none.
func Find(words []string) (*Command, []string) { return lookup(words) }

// Check parses a command line without running it and returns the usage error Execute
// would print, without the "error: " prefix; nil when the line would run (the TUI command
// line checks a line before it runs it, 16 §9.4). Errors a command finds while running
// are not checked.
func Check(argv []string) error {
	if len(argv) == 0 || argv[0] == "help" || argv[0] == "--help" || argv[0] == "-h" {
		return nil
	}
	c, rest := lookup(argv)
	if c == nil {
		return fmt.Errorf("unknown command %q (archo help)", strings.Join(argv, " "))
	}
	if len(rest) > 0 && (rest[len(rest)-1] == "--help" || rest[len(rest)-1] == "-h") {
		return nil
	}
	a, err := parse(c, rest)
	if err != nil {
		return err
	}
	if v := a.Str("game-version"); v != "" && !gameVersionRe.MatchString(v) {
		return errors.New("--game-version must look like 1.6")
	}
	return nil
}

// UsageError is a bad invocation.
type UsageError struct {
	Msg string
	Cmd *Command
}

func (e *UsageError) Error() string {
	if e.Cmd != nil {
		return e.Msg + "\nusage: " + e.Cmd.Usage()
	}
	return e.Msg
}

func parse(c *Command, rest []string) (*Args, error) {
	a, err := parseArgs(c, rest)
	var ue *UsageError
	if c.Moved != "" && errors.As(err, &ue) {
		ue.Msg += "\n" + c.Moved
	}
	return a, err
}

func parseArgs(c *Command, rest []string) (*Args, error) {
	a := &Args{flags: map[string][]string{}}
	for i := 0; i < len(rest); i++ {
		w := rest[i]
		if w == "--" {
			a.Pos = append(a.Pos, rest[i+1:]...)
			break
		}
		if !strings.HasPrefix(w, "--") || len(w) == 2 {
			a.Pos = append(a.Pos, w)
			continue
		}
		name, val, hasVal := strings.Cut(w[2:], "=")
		var f *Flag
		for j := range c.Flags {
			if c.Flags[j].Name == name {
				f = &c.Flags[j]
			}
		}
		if f == nil {
			return nil, &UsageError{Msg: fmt.Sprintf("unknown flag --%s", name), Cmd: c}
		}
		if f.Value == "" {
			if hasVal {
				return nil, &UsageError{Msg: fmt.Sprintf("--%s takes no value", name), Cmd: c}
			}
			a.flags[name] = append(a.flags[name], "")
			continue
		}
		if !hasVal {
			if i+1 >= len(rest) {
				msg := fmt.Sprintf("--%s needs a value", name)
				if takesRef(f.Value) {
					msg = fmt.Sprintf("--%s needs a value (%s)", name, commentHint)
				}
				return nil, &UsageError{Msg: msg, Cmd: c}
			}
			i++
			val = rest[i]
		}
		if len(a.flags[name]) > 0 && !f.Multi {
			return nil, &UsageError{Msg: fmt.Sprintf("--%s given twice", name), Cmd: c}
		}
		a.flags[name] = append(a.flags[name], val)
	}
	if len(a.Pos) < c.MinArgs && takesRef(c.Args) {
		return nil, &UsageError{Msg: "wrong number of arguments (" + commentHint + ")", Cmd: c}
	}
	if len(a.Pos) < c.MinArgs || (c.MaxArgs >= 0 && len(a.Pos) > c.MaxArgs) {
		return nil, &UsageError{Msg: "wrong number of arguments", Cmd: c}
	}
	return a, nil
}

// commentHint explains a mod reference the shell dropped: a player who types
// `archo enable #nyh3` in PowerShell or bash runs `archo enable` (13 §3.3). It never
// writes "archo … #ref", which ShellSafe would rewrite.
const commentHint = "in PowerShell and bash a word starting with # is a comment: write a mod reference as nyh3, not #nyh3"

// refsOrAll is for commands that can act on every item: with no mod named they need --all,
// so a shell that ate `#nyh3` cannot turn `stage restore #nyh3` into "restore all" (13 §3.3).
func refsOrAll(a *Args) error {
	switch {
	case len(a.Pos) > 0 && a.Bool("all"):
		return &UsageError{Msg: "name the mods or use --all, not both"}
	case len(a.Pos) == 0 && !a.Bool("all"):
		return &UsageError{Msg: "name the mods, or use --all (" + commentHint + ")"}
	}
	return nil
}

// takesRef: a usage placeholder for a mod reference (<ref>, <ref…>, <A>, <mod>…), the
// argument a shell can drop as a comment; <p:ref>, <q:n> and the like start with a letter.
func takesRef(usage string) bool {
	for _, p := range []string{"<ref>", "<ref…>", "ref…]", "<A>", "<B>", "<mod>"} {
		if strings.Contains(usage, p) {
			return true
		}
	}
	return false
}

// Exit codes.
const (
	ExitOK        = 0
	ExitError     = 1
	ExitUsage     = 2
	ExitAmbiguous = 3
)

// Execute runs one command line (without the program name) and returns its output text and
// exit code. Errors are rendered as text too, so every surface prints the same thing.
func Execute(ap *app.App, argv []string) (string, int) {
	return ExecuteContext(context.Background(), ap, argv)
}

// ExecuteContext is Execute with cancellation for commands that wait for a process.
func ExecuteContext(ctx context.Context, ap *app.App, argv []string) (string, int) {
	if len(argv) == 0 || argv[0] == "help" || argv[0] == "--help" || argv[0] == "-h" {
		return Help().String(), ExitOK
	}
	if ap.Uninstalled {
		return "error: RimArcho was uninstalled; close it\n", ExitError
	}
	c, rest := lookup(argv)
	if c == nil {
		return fmt.Sprintf("error: unknown command %q (archo help)\n", strings.Join(argv, " ")), ExitUsage
	}
	if len(rest) > 0 && (rest[len(rest)-1] == "--help" || rest[len(rest)-1] == "-h") {
		return CommandHelp(c).String(), ExitOK
	}
	a, err := parse(c, rest)
	if err != nil {
		if ue := (*UsageError)(nil); IsMCP(ctx) && errors.As(err, &ue) {
			return usageText(ctx, ue), ExitUsage
		}
		return "error: " + err.Error() + "\n", ExitUsage
	}
	if v := a.Str("game-version"); v != "" {
		if !gameVersionRe.MatchString(v) {
			return "error: --game-version must look like 1.6\n", ExitUsage
		}
		prev := ap.GameVersion
		ap.GameVersion = v
		defer func() { ap.GameVersion = prev }()
	}
	cctx := &Ctx{App: ap, Context: ctx}
	doc, err := c.Run(cctx, a)
	if err != nil {
		var amb *app.Ambiguous
		if errors.As(err, &amb) {
			out := ambiguousDoc(ap, amb, c, rest).String()
			if IsMCP(ctx) {
				out = MCPHintsIn(ctx, out)
			}
			return out, ExitAmbiguous
		}
		var ue *UsageError
		if errors.As(err, &ue) {
			if ue.Cmd == nil {
				ue.Cmd = c
			}
			return usageText(ctx, ue), ExitUsage
		}
		// Errors suggest commands too ("x is not enabled (archo enable #x)").
		msg := err.Error()
		var re *app.RefError
		if IsMCP(ctx) && errors.As(err, &re) && re.Find != "" {
			said := re.MCPError()
			if f, ok := ctx.Value(callFormKey{}).(CallForm); ok {
				said = re.MCPErrorAs(f("find_mods", []CallArg{{Name: "query", Value: re.Find}}))
			}
			msg = strings.Replace(msg, re.Error(), said, 1)
		}
		out := render.ShellSafe("error: " + msg + "\n")
		if IsMCP(ctx) {
			out = MCPHintsIn(ctx, out)
		}
		return out, ExitError
	}
	out := doc.String()
	// The guide describes both surfaces on purpose, and a raw document is file content.
	if IsMCP(ctx) && doc.Raw == "" && c.Name != "guide" {
		out = MCPHintsIn(ctx, out)
	}
	return out, cctx.ExitCode
}

// usageText is a usage error; an MCP client gets it without the parts for a shell (clientText).
func usageText(ctx context.Context, ue *UsageError) string {
	out := render.ShellSafe("error: " + ue.Error() + "\n")
	if IsMCP(ctx) {
		out = MCPHintsIn(ctx, out)
	}
	return out
}

type mcpKey struct{}

// ForMCP marks a command as an MCP tool call. The text stays the CLI's, except that a
// reference matching nothing suggests the find_mods tool instead of archo find (13 §3.3):
// agents never ran the CLI to recover (MCP review 2026-11-04 §2.3), and that the commands it
// suggests (next:, fix:, "(archo log --all)") are written as the MCP calls that do the same
// (MCPHints).
func ForMCP(ctx context.Context) context.Context { return context.WithValue(ctx, mcpKey{}, true) }

// IsMCP reports whether ctx is an MCP tool call (ForMCP).
func IsMCP(ctx context.Context) bool { v, _ := ctx.Value(mcpKey{}).(bool); return v }

type callFormKey struct{}

// CallArg is one argument of an MCP call a result suggests: a value, or a list of them.
type CallArg struct {
	Name, Value string
	List        []string
}

// CallForm writes an MCP call a result suggests. Without one a call names its tool directly
// (`get_mod ref=#a3f9`); the grouped tool set runs its tools through two others (14 §3).
type CallForm func(tool string, args []CallArg) string

// WithCallForm makes the results of an MCP tool call suggest calls in form f.
func WithCallForm(ctx context.Context, f CallForm) context.Context {
	return context.WithValue(ctx, callFormKey{}, f)
}

type shellKey struct{}

// FromShell marks a command typed to the archo program itself (cli.Run), as opposed to the
// command panel of the window or the TUI, whose commands are the player's.
func FromShell(ctx context.Context) context.Context { return context.WithValue(ctx, shellKey{}, true) }

// IsShell reports whether ctx is a command given to the archo program (FromShell).
func IsShell(ctx context.Context) bool { v, _ := ctx.Value(shellKey{}).(bool); return v }

// Help lists every command.
func Help() *render.Doc {
	d, root := render.New("archo — RimWorld mod manager (CLI; run archo without arguments for the TUI)")
	var rows [][]string
	for _, c := range Commands() {
		if c.Hidden {
			continue
		}
		u := c.Name
		if c.Args != "" {
			u += " " + c.Args
		}
		rows = append(rows, []string{u, c.Summary})
	}
	root.Section("commands").AddColumns(rows)
	root.KV("references", "#<id> instance, L#<id> lineage, pkg:<packageId> or the bare packageId, ws:<workshopId>, q:<n> question, src:<label> source, scan:<n>, pattern:<id> error pattern")
	root.KV("global flags", "--env <name> (use another Game Config for this command)")
	return d
}

var gameVersionRe = regexp.MustCompile(`^\d+\.\d+$`)

// gameVersionFlag is accepted by the analysis commands (05 §3).
var gameVersionFlag = Flag{Name: "game-version", Value: "<X.Y>", Help: "analyse for another game version than the Game Config's"}

// CommandHelp is `archo <command> --help`: the usage line, the summary and each flag.
func CommandHelp(c *Command) *render.Doc {
	d, root := render.New(c.Usage())
	root.Add(c.Summary)
	if len(c.Flags) > 0 {
		fl := root.Section("flags")
		for _, f := range c.Flags {
			l := "--" + f.Name
			if f.Value != "" {
				l += " " + f.Value
			}
			if f.Help != "" {
				l += "  " + f.Help
			}
			fl.Add(l)
		}
	}
	if len(c.Notes) > 0 {
		notes := root.Section("notes")
		for _, l := range c.Notes {
			notes.Add(l)
		}
	}
	return d
}
