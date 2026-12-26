package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ToumanLin/RimArcho/internal/cmds"
)

// The grouped set (14 §3, `archo mcp --tools grouped`): a client sees three tools and
// reaches every other one by name. catalog lists the tools by section and describes one;
// run_read runs a call that only reads; run_change runs one that changes something. Two
// tools and not one, because clients approve per tool: "always allow" on reading must never
// cover a change. A tool's section and its reading calls are part of its row in the tool
// table, its arguments are checked against its own schema, and it runs through the handler
// the other sets use.

const (
	catalogTool   = "catalog"
	runReadTool   = "run_read"
	runChangeTool = "run_change"
)

// section is where the catalog lists a tool.
type section string

const (
	secLibrary     section = "library"
	secLists       section = "lists"
	secTags        section = "tags"
	secWorkshop    section = "workshop"
	secDiagnostics section = "diagnostics"
	secGame        section = "game"
	secOptions     section = "options"
	secLooks       section = "looks"
	secSaves       section = "saves"
	secPacks       section = "packs"
	secRimArcho    section = "rimarcho"
)

// sections are the catalog's groups in its order, with what each is for.
var sections = []struct {
	name section
	what string
}{
	{secLibrary, "the Mods on this computer: search, one Mod's details and copies, what changed, backups"},
	{secLists, "Mod lists (plans): enable, disable, order, undo, save, history, rules, export and import"},
	{secTags, "the player's tags, aliases and notes on Mods"},
	{secWorkshop, "Mods RimArcho downloads and updates itself; publishing the player's own Mod"},
	{secDiagnostics, "errors and conflicts: game log, problems, Defs, patches, Harmony, files, C# source"},
	{secGame, "start the game, test runs, lag, memory"},
	{secOptions, "Mod options (settings files)"},
	{secLooks, "which Mod's textures the game shows; texture conversion"},
	{secSaves, "saves: what is in one, whether it loads, fix, back up, recycle"},
	{secPacks, "packs: a list with its own Mod copies and saves"},
	{secRimArcho, "overview (status), workflows (guide), what RimArcho did, maintenance, uninstall preview"},
}

// section puts a tool in a group of the catalog.
func (t tool) section(s section) tool { t.sec = s; return t }

// readRule is a kind of call that only reads: param has one of the values ("" when it is
// left out) and without, when set, is left out.
type readRule struct {
	param   string
	values  []string
	without string
}

// reads says which calls of a tool only read, for a tool that also changes things. Every
// other call of it is a change: an action nobody classified must not pass as a read.
func (t tool) reads(param string, values ...string) tool {
	return t.readsWithout("", param, values...)
}

// readsWithout is reads for calls that also leave the parameter without out.
func (t tool) readsWithout(without, param string, values ...string) tool {
	t.readRule = append(slices.Clone(t.readRule), readRule{param, values, without})
	return t
}

// onlyReads reports whether the call in (the tool's argument struct) changes nothing: the
// tool's reading calls when it has a list of them, else its read-only annotation. It judges
// the decoded arguments, the ones the call runs with.
func (t tool) onlyReads(in any) bool {
	if len(t.readRule) == 0 {
		return t.readOnly
	}
	v := reflect.ValueOf(in)
	return slices.ContainsFunc(t.readRule, func(r readRule) bool {
		return slices.Contains(r.values, argText(v, r.param)) && (r.without == "" || argText(v, r.without) == "")
	})
}

// argText is argument name of a decoded call as text, "" when it is left out (or false).
func argText(in reflect.Value, name string) string {
	for i := 0; i < in.NumField(); i++ {
		if n, _, _ := strings.Cut(in.Type().Field(i).Tag.Get("json"), ","); n != name {
			continue
		}
		if in.Field(i).IsZero() {
			return ""
		}
		return fmt.Sprint(in.Field(i).Interface())
	}
	return ""
}

// kind says which of the two run tools takes t's calls, for the catalog.
func (t tool) kind() string {
	change := "change"
	if t.destructive {
		change = "change (destructive)"
	}
	if len(t.readRule) == 0 {
		if t.readOnly {
			return "read"
		}
		return change
	}
	var when []string
	for _, r := range t.readRule {
		var vs []string
		for _, v := range r.values {
			if v != "" {
				vs = append(vs, v)
			}
		}
		w := r.param + "=" + strings.Join(vs, "|")
		if r.without != "" {
			w += " without " + r.without
		}
		when = append(when, w)
	}
	return "read with " + strings.Join(when, ", ") + "; else " + change
}

// GroupedInstructions is Instructions for the grouped set: how to reach a tool, then the
// same rules.
const GroupedInstructions = `RimArcho knows one RimWorld installation: every Mod copy, the player's Mod lists (plans; one is current), tags, saves, Defs, patches, Harmony patches, the game log and decompiled C#.
Its tools are run by name through run_read (only reads) and run_change (changes something), with the tool's arguments in args: run_read {"tool":"find_mods","args":{"query":"vehicle"}}. catalog finds them: group=<name> lists a group, tool=<name> gives one tool's arguments. Look a tool up before its first use instead of guessing; results and guides also name tools directly (get_mod ref=#a3f9): run those the same way.
References in results (#id, L#id, pkg:, ws:, p:<hex>, E<n>, sv:) pass straight to other tools. Results cap at 24 KB: narrow the call instead of all=true.
For an overview run status. For a game error or crash run guide topic=diagnose first, then analyze_log; a patcher or a mentioned Mod is not the cause without further evidence.
List edits (edit_loadout) are stored at once and undoable, and never touch the game until save_loadout or launch_game. Never edit Workshop files in place: pin_mod first. Rebuild code with dotnet build only, never csc.
Calls the catalog marks destructive write game or Mod files, start the game or are hard to undo: show the player the dry run (dry_run=true, also through run_change) where there is one, and ask before the real call. guide topic=<tool name> is a tool's full reference.`

// groupedTools are the three tools the set serves.
func groupedTools() []*sdk.Tool {
	var names []any
	var list []string
	for _, s := range sections {
		names = append(names, string(s.name))
		list = append(list, string(s.name))
	}
	str := func(help string) *jsonschema.Schema { return &jsonschema.Schema{Type: "string", Description: help} }
	run := func(names string) *jsonschema.Schema {
		return &jsonschema.Schema{Type: "object", Required: []string{"tool"}, AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
			PropertyOrder: []string{"tool", "args"},
			Properties: map[string]*jsonschema.Schema{
				"tool": str("tool name, e.g. " + names),
				"args": {Type: "object", Description: "that tool's arguments, as catalog tool=<name> shows them"},
			}}
	}
	group := str("list this group's tools")
	group.Enum = names
	return []*sdk.Tool{
		{Name: catalogTool, Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)},
			Description: "Find RimArcho's tools. No arguments: every group with its tool names. group: its tools, one line each. tool: one tool's description and arguments. Groups: " + strings.Join(list, ", ") + ".",
			InputSchema: &jsonschema.Schema{Type: "object", AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}}, PropertyOrder: []string{"group", "tool"},
				Properties: map[string]*jsonschema.Schema{"group": group, "tool": str("describe this tool")}}},
		{Name: runReadTool, Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(true)},
			Description: "Run a RimArcho tool that only reads (search Mods, problems, log, saves, history). Refuses a call that would change anything.",
			InputSchema: run("status, find_mods, analyze_log")},
		{Name: runChangeTool, Annotations: &sdk.ToolAnnotations{DestructiveHint: ptr(true), OpenWorldHint: ptr(true)},
			Description: "Run a RimArcho tool that changes something: Mod lists, tags, files, subscriptions, saves, starting the game. For calls the catalog marks destructive, pass dry_run=true first where the tool has it and ask the player.",
			InputSchema: run("edit_loadout, set_player_data, save_loadout")},
	}
}

func (s *Server) addGrouped() {
	for _, t := range groupedTools() {
		s.srv.AddTool(t, func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			raw := req.Params.Arguments
			if t.Name == catalogTool {
				text, err := catalogCall(raw)
				if err != nil {
					return textResult("error: "+err.Error()+"\n", true), nil
				}
				return textResult(text, false), nil
			}
			return s.runNamed(ctx, req, t.Name, raw)
		})
	}
}

// runNamed is run_read and run_change: the named tool's own handler with its own arguments.
func (s *Server) runNamed(ctx context.Context, req *sdk.CallToolRequest, via string, raw []byte) (*sdk.CallToolResult, error) {
	fail := func(err error) (*sdk.CallToolResult, error) {
		return textResult("error: "+strings.TrimRight(err.Error(), "\n")+"\n", true), nil
	}
	t, args, err := namedCall(via, raw)
	if err != nil {
		return fail(err)
	}
	in, err := t.check(args)
	if err != nil {
		return fail(err)
	}
	argv := t.argvFor(in)
	if len(argv) == 1 && strings.ContainsRune(argv[0], ' ') { // the builder's refusal (runMode)
		return fail(fmt.Errorf("%s\n%s", argv[0], t.shape()))
	}
	read := t.onlyReads(in)
	if via == runReadTool && !read {
		return fail(fmt.Errorf("this call of %s changes something, and run_read only reads (%s: %s). Run it with run_change, the same tool and args", t.name, t.name, t.kind()))
	}
	// A read through run_change is run as the read it is: it asks for more approval, not less.
	res, _, err := s.runMode(ctx, req, envOf(in), argv, read)
	if err == nil && t.name == "guide" {
		for _, c := range res.Content {
			if tc, ok := c.(*sdk.TextContent); ok {
				tc.Text = groupedGuide(tc.Text)
			}
		}
	}
	return res, err
}

// namedCall reads the arguments of run_read or run_change: the tool and its own arguments
// ({} when left out). args written as a string of JSON is taken as the object it holds.
func namedCall(via string, raw []byte) (tool, []byte, error) {
	var t tool
	usage := via + ` takes {"tool":"<name>","args":{…}}; catalog lists the tools`
	m := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &m); err != nil {
			return t, nil, fmt.Errorf("%s", usage)
		}
	}
	var name string
	if json.Unmarshal(m["tool"], &name) != nil || name == "" {
		return t, nil, fmt.Errorf("tool is missing: %s", usage)
	}
	t, err := findTool(name)
	if err != nil {
		return t, nil, err
	}
	for _, k := range sortedKeys(m) {
		if k != "tool" && k != "args" {
			return t, nil, fmt.Errorf("%q belongs inside args: {\"tool\":%q,\"args\":{%q:…}}\n%s", k, name, k, t.shape())
		}
	}
	args := bytes.TrimSpace(m["args"])
	if len(args) == 0 || string(args) == "null" {
		return t, []byte("{}"), nil
	}
	var text string
	if args[0] == '"' && json.Unmarshal(args, &text) == nil {
		if args = bytes.TrimSpace([]byte(text)); len(args) == 0 {
			args = []byte("{}")
		}
	}
	return t, args, nil
}

func findTool(name string) (tool, error) {
	if name == "catalog" || name == runReadTool || name == runChangeTool {
		return tool{}, fmt.Errorf("%s is a tool of its own: call it directly, not through %s or %s", name, runReadTool, runChangeTool)
	}
	var near, about []string
	for _, t := range Tools() {
		if t.name == name {
			return t, nil
		}
		for _, w := range strings.Split(strings.ToLower(name), "_") {
			w = strings.TrimSuffix(w, "s")
			if len(w) < 3 || slices.Contains([]string{"get", "list", "manage", "set", "mod", "rimarcho"}, w) {
				continue
			}
			if strings.Contains(t.name, w) {
				near = append(near, t.name)
				break
			}
			if strings.Contains(strings.ToLower(t.desc), w) {
				about = append(about, t.name)
				break
			}
		}
	}
	near = append(near, about...)
	near = near[:min(len(near), 5)]
	msg := fmt.Sprintf("no tool %q", name)
	if len(near) > 0 {
		msg += "; did you mean " + strings.Join(near, ", ") + "?"
	}
	return tool{}, fmt.Errorf("%s (catalog without arguments lists every tool)", msg)
}

func sortedKeys[V any](m map[string]V) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

// check validates a call's arguments against the tool's own schema and decodes them. An
// error names the field and ends with the arguments the tool takes.
func (t tool) check(args []byte) (any, error) {
	bad := func(format string, a ...any) (any, error) {
		return nil, fmt.Errorf("%s: %s\n%s", t.name, fmt.Sprintf(format, a...), t.shape())
	}
	sc, err := t.schema()
	if err != nil {
		return nil, err
	}
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(args, &m); err != nil {
		return bad("args must be a JSON object")
	}
	for _, k := range sortedKeys(m) {
		p := sc.Properties[k]
		if p == nil {
			return bad("no argument %q", k)
		}
		var v any
		if err := json.Unmarshal(m[k], &v); err != nil {
			return bad("argument %q: %v", k, err)
		}
		r, err := p.CloneSchemas().Resolve(nil)
		if err != nil {
			return nil, err
		}
		if r.Validate(v) != nil {
			return bad("argument %q must be %s, not %s", k, schemaType(p), clip(string(m[k]), 80))
		}
	}
	for _, k := range sc.Required {
		if _, ok := m[k]; !ok {
			return bad("argument %q is missing", k)
		}
	}
	in, err := t.decode(args)
	if err != nil {
		return bad("%s", strings.TrimPrefix(err.Error(), t.name+": "))
	}
	return in, nil
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// schemaType is an argument's type in words.
func schemaType(p *jsonschema.Schema) string {
	types := p.Types
	if p.Type != "" {
		types = []string{p.Type}
	}
	switch {
	case slices.Contains(types, "array"):
		return "a list of strings"
	case slices.Contains(types, "object"):
		return "an object of strings"
	case slices.Contains(types, "integer"):
		return "a whole number"
	case slices.Contains(types, "boolean"):
		return "true or false"
	}
	return "a string"
}

// shape is the arguments a tool takes, one line each, for an error.
func (t tool) shape() string {
	sc, err := t.schema()
	if err != nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s takes:", t.name)
	for _, k := range propertyNames(sc) {
		p := sc.Properties[k]
		need := ""
		if slices.Contains(sc.Required, k) {
			need = ", required"
		}
		fmt.Fprintf(&b, "\n  %s (%s%s)", k, schemaType(p), need)
		if p.Description != "" {
			b.WriteString(": " + p.Description)
		}
	}
	return b.String()
}

// propertyNames is a schema's arguments in the tool's own order, env last: most calls leave
// it out.
func propertyNames(sc *jsonschema.Schema) []string {
	names := slices.Clone(sc.PropertyOrder)
	if i := slices.Index(names, "env"); i >= 0 {
		names = append(slices.Delete(names, i, i+1), "env")
	}
	return names
}

// catalogCall is the catalog tool: the index, one group or one tool.
func catalogCall(raw []byte) (string, error) {
	var in struct{ Group, Tool string }
	if len(bytes.TrimSpace(raw)) > 0 {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if err := d.Decode(&in); err != nil {
			return "", fmt.Errorf("catalog takes group or tool, both strings: %v", err)
		}
	}
	if in.Tool != "" {
		t, err := findTool(in.Tool)
		if err != nil {
			return "", err
		}
		return t.page()
	}
	if in.Group != "" {
		return catalogGroup(in.Group)
	}
	return catalogIndex(), nil
}

func catalogIndex() string {
	var b strings.Builder
	b.WriteString("groups (catalog group=<name> or tool=<name> for more):\n")
	for _, s := range sections {
		var names []string
		for _, t := range Tools() {
			if t.sec == s.name {
				names = append(names, t.name)
			}
		}
		fmt.Fprintf(&b, "  %s: %s — %s\n", s.name, s.what, strings.Join(names, ", "))
	}
	return b.String()
}

func catalogGroup(name string) (string, error) {
	var in []tool
	for _, t := range Tools() {
		if string(t.sec) == name {
			in = append(in, t)
		}
	}
	if len(in) == 0 {
		if t, err := findTool(name); err == nil { // a tool name given as the group
			return t.page()
		}
		return "", fmt.Errorf("no group %q\n%s", name, catalogIndex())
	}
	if len(in) == 1 { // one line would only send the client on to the tool
		return in[0].page()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (* = required; catalog tool=<name> explains the arguments):\n", name)
	for _, t := range in {
		sc, err := t.schema()
		if err != nil {
			return "", err
		}
		var ps []string
		for _, k := range propertyNames(sc) {
			if k == "env" {
				continue
			}
			if slices.Contains(sc.Required, k) {
				k += "*"
			}
			ps = append(ps, k)
		}
		fmt.Fprintf(&b, "  %s {%s} [%s] %s\n", t.name, strings.Join(ps, ", "), t.kind(), firstSentence(t.desc))
	}
	return b.String(), nil
}

// firstSentence is a description's first sentence, or its first clause when that is long.
func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i > 0 {
		s = s[:i+1]
	}
	return s
}

// page is one tool in full: how to run it, its description, its input schema (the one
// --tools all serves) and an example.
func (t tool) page() (string, error) {
	sc, err := t.schema()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s [%s]\n%s\n", t.name, t.kind(), t.desc)
	fmt.Fprintf(&b, "args schema: %s\n", compactJSON(sc))
	if g, ok := cmds.Guide(t.name); ok {
		if _, rest, ok := strings.Cut(groupedGuide(g), "\nExample: "); ok {
			line, _, _ := strings.Cut(rest, "\n")
			b.WriteString("example: " + line + "\n")
		}
	}
	fmt.Fprintf(&b, "full reference: %s\n", callForm("guide", []cmds.CallArg{{Name: "topic", Value: t.name}}))
	return b.String(), nil
}

func compactJSON(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return ""
	}
	return strings.TrimSpace(b.String())
}

// callForm writes a suggested call for the grouped set: run_read or run_change with the
// tool and its arguments in their own types.
func callForm(name string, args []cmds.CallArg) string {
	t, err := findTool(name)
	if err != nil {
		return name
	}
	var b strings.Builder
	for i, a := range args {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(compactJSON(a.Name) + ":" + compactJSON(t.typed(a)))
	}
	return t.runCall("{" + b.String() + "}")
}

// typed is a suggested argument in the type the tool takes; a placeholder stays text.
func (t tool) typed(a cmds.CallArg) any {
	if a.List != nil {
		return a.List
	}
	for i := 0; i < t.in.NumField(); i++ {
		f := t.in.Field(i)
		if n, _, _ := strings.Cut(f.Tag.Get("json"), ","); n != a.Name {
			continue
		}
		switch f.Type.Kind() {
		case reflect.Bool:
			return a.Value == "true"
		case reflect.Int:
			if n, err := strconv.Atoi(a.Value); err == nil {
				return n
			}
		case reflect.Slice:
			return []string{a.Value}
		}
	}
	return a.Value
}

// runCall is the call that runs t with args (a JSON object).
func (t tool) runCall(args string) string {
	via := runChangeTool
	if in, err := t.decode([]byte(args)); err == nil && t.onlyReads(in) || err != nil && t.readOnly && len(t.readRule) == 0 {
		via = runReadTool
	}
	if args == "{}" {
		return fmt.Sprintf(`%s {"tool":%q}`, via, t.name)
	}
	return fmt.Sprintf(`%s {"tool":%q,"args":%s}`, via, t.name, args)
}

// groupedGuide is a guide text for the grouped set: its example calls (`get_def {…}`) as
// calls of run_read or run_change, and every tool within reach.
func groupedGuide(text string) string {
	text = strings.NewReplacer(
		"guide: topics (MCP: guide topic=<topic>; CLI: archo guide <topic>)", `guide: topics (run_read {"tool":"guide","args":{"topic":"<topic>"}})`,
		"only with archo mcp --tools all:", "more tools:",
		"Only with --tools all: ", "",
		" (--tools all)", "",
	).Replace(text)
	var b strings.Builder
	for {
		i, t := nextExample(text)
		if i < 0 {
			return b.String() + text
		}
		b.WriteString(text[:i])
		rest := text[i+len(t.name)+1:]
		d := json.NewDecoder(strings.NewReader(rest))
		var args json.RawMessage
		if d.Decode(&args) != nil {
			b.WriteString(t.name + " ")
			text = rest
			continue
		}
		b.WriteString(t.runCall(string(args)))
		text = rest[d.InputOffset():]
	}
}

// nextExample finds the next `tool {` in a guide text.
func nextExample(text string) (int, tool) {
	at, found := -1, tool{}
	for _, t := range Tools() {
		for from := 0; ; {
			i := strings.Index(text[from:], t.name+" {")
			if i < 0 {
				break
			}
			i += from
			if i == 0 || !isNameByte(text[i-1]) {
				if at < 0 || i < at {
					at, found = i, t
				}
				break
			}
			from = i + 1
		}
	}
	return at, found
}

func isNameByte(c byte) bool {
	return c == '_' || c == '"' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
