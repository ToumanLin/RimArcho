package mcp

// Looks (21): which Mod's textures the game shows where several Mods of the plan ship the
// same texture path, the choices that decide it, and the styles and random variants that
// keep a Mod's version beside it. A read tool and a change tool over `archo looks …`, so
// the text and the safety (a rebuild refused while a game runs keeps the choices, 21 §4)
// are the CLI's.
func looksTools() []tool {
	return []tool{
		reg("list_looks", true, false, descListLooks, ListLooksArgv).section(secLooks).allOnly(),
		// The writes land in RimArcho's own generated Mods, never in a Mod or a save, and
		// each has its undo (21 §3.3, §5.1): not destructive, like edit_loadout.
		reg("manage_looks", false, false, descManageLooks, ManageLooksArgv).section(secLooks).allOnly(),
	}
}

// ListLooksIn is list_looks.
type ListLooksIn struct {
	Env    string `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Action string `json:"action,omitempty" jsonschema:"list (default), show, styles or style_choices"`
	Look   string `json:"look,omitempty" jsonschema:"show, style_choices: the look id"`
	Mod    string `json:"mod,omitempty" jsonschema:"list: only looks this mod has a texture of"`
	From   string `json:"from,omitempty" jsonschema:"style_choices: the mod whose version would be kept"`
	Filter string `json:"filter,omitempty" jsonschema:"list: overridden, overriding, mixed, chosen or nodef"`
	Search string `json:"search,omitempty" jsonschema:"list: text in the look id or a Def"`
	All    bool   `json:"all,omitempty" jsonschema:"list: every look (default: 30)"`
}

// ListLooksArgv maps list_looks to looks, looks show, looks style list and looks style choices.
func ListLooksArgv(in ListLooksIn) []string {
	switch in.Action {
	case "", "list":
		return argv("looks").str("mod", in.Mod).str("filter", in.Filter).str("search", in.Search).flag("all", in.All).a
	case "show":
		if in.Look == "" {
			return needsLook("list_looks", in.Action)
		}
		return argv("looks", "show").pos(in.Look).a
	case "styles":
		return []string{"looks", "style", "list"}
	case "style_choices":
		if in.Look == "" {
			return needsLook("list_looks", in.Action)
		}
		return argv("looks", "style", "choices").pos(in.Look).str("from", in.From).a
	}
	return unknown("list_looks", in.Action)
}

// needsLook refuses an action that names one look without one, instead of passing the CLI's
// usage line back as the answer.
func needsLook(tool, action string) []string {
	return []string{tool + " action=" + action + " needs look=<id>: list_looks lists the looks"}
}

// ManageLooksIn is manage_looks.
type ManageLooksIn struct {
	Env      string  `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Action   string  `json:"action" jsonschema:"apply, undo, rebuild, style_add or style_remove"`
	Look     string  `json:"look,omitempty" jsonschema:"the look id"`
	From     string  `json:"from,omitempty" jsonschema:"apply, style_add: the mod of the plan whose textures to show or keep"`
	Slots    StrList `json:"slots,omitempty" jsonschema:"apply: only these slots (default: the entire look)"`
	Scope    string  `json:"scope,omitempty" jsonschema:"apply, undo: plan (default) or all (every plan)"`
	Category string  `json:"category,omitempty" jsonschema:"style_add: a style in this StyleCategoryDef"`
	Random   bool    `json:"random,omitempty" jsonschema:"style_add with category: new items may also get it at random"`
	Variant  string  `json:"variant,omitempty" jsonschema:"style_add: a random variant of default or of this ThingStyleDef"`
	Entry    string  `json:"entry,omitempty" jsonschema:"style_remove: the entry number (action=styles)"`
	DryRun   bool    `json:"dry_run,omitempty" jsonschema:"show what would be written, change nothing"`
}

// ManageLooksArgv maps manage_looks to looks apply/undo/rebuild and looks style add/remove.
func ManageLooksArgv(in ManageLooksIn) []string {
	var b *builder
	switch in.Action {
	case "apply":
		b = argv("looks", "apply").pos(in.Look).str("from", in.From)
		for _, s := range in.Slots {
			b.str("slot", s)
		}
		b.str("scope", in.Scope)
	case "undo":
		b = argv("looks", "undo").pos(in.Look).str("scope", in.Scope)
	case "rebuild":
		b = argv("looks", "rebuild")
	case "style_add":
		b = argv("looks", "style", "add").pos(in.Look).str("from", in.From).str("category", in.Category).flag("random", in.Random).str("variant", in.Variant)
	case "style_remove":
		b = argv("looks", "style", "remove").pos(in.Entry)
	default:
		return unknown("manage_looks", in.Action)
	}
	return b.flag("dry-run", in.DryRun).a
}
