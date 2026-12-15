package cmds

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// Publishing a player's own Mod (13 §4.4). A call previews; --yes with the preview's
// token publishes. The maintainer's Archo Monitor release is monitorpublish.go.

var workshopPublishCommand = &Command{
	Name: "workshop publish", Args: "<mod>", MinArgs: 1, MaxArgs: 1,
	Summary: "publish or update your own Mod on the Steam Workshop without starting the game: shows a preview; --yes with its token publishes (Windows, Linux or macOS, Steam running and signed in)",
	Moved:   "Archo Monitor's release is now archo monitor publish (maintainer), and --mod <folder> is now the argument: archo workshop publish <folder>",
	Flags: []Flag{
		{Name: "new-item", Help: "first publish: create the item, private unless --visibility; refused when the Mod already has an item ID"},
		{Name: "item", Value: "<id>", Help: "update this item instead of the one in About/PublishedFileId.txt"},
		{Name: "note", Value: "<text>", Help: "change note of this version, at most 8000 bytes"},
		{Name: "visibility", Value: "public|unlisted|private|friends", Help: "set visibility (default: private on a first publish, kept on an update)"},
		{Name: "description", Value: "<file>", Help: "page description from a Steam BBCode file, at most 8000 bytes (default: About.xml's on a first publish, kept on an update)"},
		{Name: "description-zh", Value: "<file>", Help: "also set the Simplified Chinese title and description, from a file like --description"},
		{Name: "description-ko", Value: "<file>", Help: "also set the Korean title and description, from a file like --description"},
		{Name: "preview", Value: "<file>", Help: "page image: PNG, JPG or GIF under 1 MB (default: the Mod's About/Preview.png; without one the page's is kept)"},
		{Name: "exclude", Value: "<path>", Multi: true, Help: "leave out this file or folder, relative to the Mod (repeatable)"},
		{Name: "show", Value: "files|left-out|warnings|description|description-zh|description-ko|note", Help: "preview one part in full instead"},
		{Name: "page", Value: "<n>", Help: "with --show: the page"},
		{Name: "dry-run", Help: "only preview, also with --yes"},
		{Name: "yes", Help: "publish what the preview showed; needs its --token"},
		{Name: "token", Value: "<token>", Help: "the preview's token: refused, before Steam is contacted, when the files, the item or a field changed since"},
	},
	Notes: []string{
		"<mod> is a Mod folder (a path, or the name of a Mod folder in this folder, which wins over a reference) or a Mod reference; a reference needs a set-up Game Config, also for a preview",
		"first publish: archo workshop publish <folder> --new-item, check the preview, then run the same command again with --yes --token <token>; the new item's ID is saved in the Mod's About/PublishedFileId.txt",
		"update: archo workshop publish <folder> --note <text>, then the same with --yes --token <token>",
		"if a first publish fails after Steam created the item, run it again without --new-item: it finishes the same item",
		"publishing needs 64-bit Windows, Linux (a native Linux game) or macOS, a set-up Game Config with the game installed, and the Steam client running and signed in to the account that owns the game and the item; RimArcho never asks for a password. On other systems you can only preview",
		"the first time, Steam may ask you to accept the Workshop legal agreement on the item page; the item stays hidden from others until you do",
	},
	Run: workshopPublishCmd,
}

func init() { register(workshopPublishCommand) }

// PublishOffline reports a publish command line that needs no open database: help, bad
// arguments, the maintainer's dry run, and a preview of a Mod folder.
func PublishOffline(argv []string) bool {
	c, rest := Find(argv)
	if c == nil || c != workshopPublishCommand && c != monitorPublishCommand {
		return false
	}
	if len(rest) > 0 && (rest[len(rest)-1] == "--help" || rest[len(rest)-1] == "-h") {
		return true
	}
	a, err := parse(c, rest)
	if err != nil {
		return true
	}
	if c == monitorPublishCommand {
		_, err := monitorPublishOptions(a)
		return err != nil || a.Bool("dry-run")
	}
	if _, err := modPublishOptions(a); err != nil {
		return true
	}
	return !confirmed(a) && publishPath(a.Pos[0], false)
}

// confirmed: --dry-run wins over --yes.
func confirmed(a *Args) bool { return a.Bool("yes") && !a.Bool("dry-run") }

// publishPath reports whether <mod> names a folder rather than a reference: no reference
// has a slash. A bare word is a folder only on the command line, whose folder is known.
func publishPath(arg string, mcp bool) bool {
	if strings.ContainsAny(arg, `/\`) || arg == "." || arg == ".." || filepath.IsAbs(arg) {
		return true
	}
	if mcp {
		return false
	}
	fi, err := os.Stat(filepath.Join(arg, "About", "About.xml"))
	return err == nil && fi.Mode().IsRegular()
}

// modPublishOptions checks the flags; workshopPublishCmd adds the folder.
func modPublishOptions(a *Args) (app.ModPublishOptions, error) {
	var o app.ModPublishOptions
	var r steamworks.PublishRequest
	r.Note = a.Str("note")
	if err := commonPublishOptions(a, &r); err != nil {
		return o, err
	}
	o = app.ModPublishOptions{Item: r.ID, New: a.Bool("new-item"), Exclude: a.List("exclude"), Note: r.Note, Visibility: r.Visibility, Preview: r.Preview}
	for flag, text := range map[string]*string{"description": &o.Description, "description-zh": &o.DescriptionZh, "description-ko": &o.DescriptionKo} {
		if a.Bool(flag) {
			var err error
			if *text, err = descriptionFile(a, flag, ""); err != nil {
				return o, err
			}
		}
	}
	switch {
	case a.Bool("show") && !slices.Contains(publishParts, a.Str("show")):
		return o, &UsageError{Msg: "--show must be one of " + strings.Join(publishParts, ", ")}
	case a.Bool("page") && !a.Bool("show"):
		return o, &UsageError{Msg: "--page works only with --show"}
	case confirmed(a) && a.Bool("show"):
		return o, &UsageError{Msg: "--show only previews; leave out --yes"}
	case confirmed(a) && a.Str("token") == "":
		return o, &UsageError{Msg: "--yes needs the --token of a preview: run the command without --yes first"}
	}
	if a.Bool("page") {
		if n, err := strconv.Atoi(a.Str("page")); err != nil || n < 1 {
			return o, &UsageError{Msg: "--page must be 1 or more"}
		}
	}
	return o, nil
}

func workshopPublishCmd(c *Ctx, a *Args) (*render.Doc, error) {
	mcp := IsMCP(c.Context)
	if err := absolutePublishFiles(a, mcp); err != nil {
		return nil, err
	}
	o, err := modPublishOptions(a)
	if err != nil {
		return nil, err
	}
	if o.Folder = a.Pos[0]; !publishPath(o.Folder, mcp) {
		ix, err := c.App.Index()
		if err != nil {
			return nil, fmt.Errorf("finding a Mod by reference needs a set-up Game Config (a folder path does not): %w", err)
		}
		m, err := ix.ResolveOne(a.Pos[0])
		if err != nil {
			return nil, err
		}
		o.Folder = c.App.ModPath(ix, m)
	}
	if confirmed(a) {
		res, err := c.App.PublishMod(c.Context, o, a.Str("token"), c.progressCtx())
		if err != nil {
			return nil, publishError(err, mcp)
		}
		return modPublishedDoc(res), nil
	}
	p, err := c.App.PreviewModPublish(o)
	if err != nil {
		return nil, publishError(err, mcp)
	}
	if part := a.Str("show"); part != "" {
		n := 1
		if a.Bool("page") {
			n, _ = strconv.Atoi(a.Str("page"))
		}
		return publishPartDoc(p, part, n, mcp)
	}
	return modPublishPreviewDoc(p, mcp), nil
}

// publishError names the flags in an error as publish_mod's parameters on MCP.
func publishError(err error, mcp bool) error {
	if !mcp {
		return err
	}
	return errors.New(strings.NewReplacer("--new-item", "new_item=true", "--item <id>", "item=<id>", "--item ", "item=",
		"--description", "description_file", "--preview", "image_file", "--exclude", "exclude").Replace(err.Error()))
}

// absolutePublishFiles: an agent does not know the MCP server's folder, so a relative path
// could name another file.
func absolutePublishFiles(a *Args, mcp bool) error {
	if !mcp {
		return nil
	}
	if p := a.Pos[0]; publishPath(p, true) && !filepath.IsAbs(p) {
		return errors.New("mod must be an absolute folder path or a Mod reference")
	}
	for flag, name := range map[string]string{"description": "description_file", "description-zh": "description_zh_file", "description-ko": "description_ko_file", "preview": "image_file"} {
		if a.Bool(flag) && !filepath.IsAbs(a.Str(flag)) {
			return errors.New(name + " must be an absolute path")
		}
	}
	return nil
}

func modPublishedDoc(res *app.ModPublishResult) *render.Doc {
	d, n := render.New(fmt.Sprintf("ws:%d %s published", res.ID, res.Plan.Item.Title))
	n.KV("item", itemPage(res.ID))
	n.KV("uploaded", fmt.Sprintf("%s, %s", render.Plural(len(res.Plan.Item.Files), "file"), render.Size(res.Plan.Item.Bytes)))
	if v := res.Plan.Request.Visibility; v != nil {
		n.KV("visibility", visibilityNames[*v])
	}
	if res.Legal {
		n.KV("action", "accept the Steam Workshop legal agreement on the item page; the item stays hidden until accepted")
	}
	switch {
	case res.IDUnsaved != nil:
		n.KV("warning", fmt.Sprintf("the item's ID could not be saved (%v): write %d in %s", res.IDUnsaved, res.ID, res.Plan.Item.IDFile))
	case res.Plan.Item.FileID == 0 && res.Plan.First:
		n.KV("id file", "saved to "+res.Plan.Item.IDFile)
	}
	return d
}

func itemPage(id uint64) string {
	return fmt.Sprintf("https://steamcommunity.com/sharedfiles/filedetails/?id=%d", id)
}

var visibilityNames = []string{"public", "friends", "private", "unlisted"}

// Both must stay below the MCP output limit together with the rest of a preview.
const (
	publishListLines = 20
	publishListBytes = 3000
	publishPageBytes = 12 << 10
)

// publishParts are the parts --show prints in full.
var publishParts = []string{"files", "left-out", "warnings", "description", "description-zh", "description-ko", "note"}

// translationParts: the --show part of each Steam language a description flag sets.
var translationParts = map[string]string{"schinese": "description-zh", "koreana": "description-ko"}

func publishPart(p *app.ModPublishPlan, part string) []string {
	var out []string
	switch part {
	case "files":
		for _, f := range p.Item.Files {
			out = append(out, fmt.Sprintf("%s  %s", lineText(f.Path), render.Size(f.Size)))
		}
	case "left-out":
		for _, l := range p.Item.LeftOut {
			out = append(out, fmt.Sprintf("%s  %s", lineText(l.Path), l.Why))
		}
	case "warnings":
		for _, w := range p.Item.Warnings {
			out = append(out, lineText(w))
		}
	case "description":
		out = textLines(p.Request.Description)
	case "description-zh", "description-ko":
		for _, t := range p.Request.Translations {
			if translationParts[t.Language] == part {
				out = append(out, textLines(t.Description)...)
			}
		}
	case "note":
		out = textLines(p.Request.Note)
	}
	return out
}

func textLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

// lineText keeps a path or a message on one line: a Linux file name may hold a line break.
func lineText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return '?'
		}
		return r
	}, s)
}

// publishPartDoc is one page of a part. It is Raw: the text is what Steam gets, so nothing
// that looks like a command or a reference in it is rewritten.
func publishPartDoc(p *app.ModPublishPlan, part string, page int, mcp bool) (*render.Doc, error) {
	var pages []string
	var sb strings.Builder
	for _, l := range publishPart(p, part) {
		if sb.Len() > 0 && sb.Len()+len(l) > publishPageBytes {
			pages = append(pages, sb.String())
			sb.Reset()
		}
		sb.WriteString(l + "\n")
	}
	if pages = append(pages, sb.String()); page > len(pages) {
		return nil, &UsageError{Msg: fmt.Sprintf("there %s", pageCount(len(pages)))}
	}
	text := fmt.Sprintf("%s of the publish preview of %s: page %d of %d, token %s\n", part, p.Item.Title, page, len(pages), p.Token)
	if body := pages[page-1]; body == "" {
		text += "(none, or not sent)\n"
	} else {
		text += "\n" + body
	}
	if page < len(pages) {
		text += "\nnext page: " + publishArg(mcp, "page", strconv.Itoa(page+1)) + "\n"
	}
	return &render.Doc{Raw: text}, nil
}

func pageCount(n int) string {
	if n == 1 {
		return "is only 1 page"
	}
	return fmt.Sprintf("are only %d pages", n)
}

// publishArg names an argument as this surface takes it.
func publishArg(mcp bool, name, value string) string {
	if mcp {
		return strings.ReplaceAll(name, "-", "_") + "=" + value
	}
	return "--" + name + " " + value
}

func modPublishPreviewDoc(p *app.ModPublishPlan, mcp bool) *render.Doc {
	item, r := p.Item, p.Request
	d, n := render.New("preview of publishing " + item.Title + ": nothing was sent and Steam was not contacted")
	n.KV("folder", item.Source)
	switch {
	case r.ID == 0:
		n.KV("item", "would create a new RimWorld Workshop item (app 294100)")
		n.KV("new ID", "would be saved to "+item.IDFile+", and uploaded in the copy of that file")
	case p.First:
		n.KV("item", fmt.Sprintf("would finish the first publish of ws:%d, which Steam already created (%s)", r.ID, itemPage(r.ID)))
	default:
		n.KV("item", fmt.Sprintf("would update ws:%d (%s)", r.ID, itemPage(r.ID)))
	}
	publishFields(n.Section("Steam fields"), p, mcp)
	files := fmt.Sprintf("files (%d, %s)", len(item.Files), render.Size(item.Bytes))
	publishList(n, files, publishPart(p, "files"), publishArg(mcp, "show", "files"))
	publishList(n, fmt.Sprintf("left out (%d)", len(item.LeftOut)), publishPart(p, "left-out"), publishArg(mcp, "show", "left-out"))
	publishList(n, fmt.Sprintf("warnings (%d)", len(item.Warnings)), publishPart(p, "warnings"), publishArg(mcp, "show", "warnings"))
	n.KV("needs", "64-bit Windows, Linux or macOS, and Steam running and signed in to the account that owns the item; the first time, accept the Workshop legal agreement on the item page")
	n.KV("token", p.Token)
	again := "run the same command again with --yes --token " + p.Token
	if mcp {
		again = "show this preview to the user and get their approval, then make the same call with confirm=true token=" + p.Token
	}
	n.KV("to publish exactly this", again)
	return d
}

// publishFields says for each Steam field whether it is replaced or kept.
func publishFields(n *render.Node, p *app.ModPublishPlan, mcp bool) {
	r := p.Request
	verb := "replaced by"
	if p.First {
		verb = "set to"
	}
	n.KV("content", "all files "+verb+" the files below")
	n.KV("title", verb+" "+r.Title)
	n.KV("tags", "all "+verb+" "+strings.Join(r.Tags, ", "))
	if r.Visibility == nil {
		n.KV("visibility", "kept as it is on Steam")
	} else {
		n.KV("visibility", verb+" "+visibilityNames[*r.Visibility])
	}
	switch {
	case r.Description != "":
		publishText(n, "description", "description", verb, r.Description, mcp)
	case p.First:
		n.KV("description", "left empty (About.xml has none)")
	default:
		n.KV("description", "kept as it is on Steam")
	}
	for _, t := range r.Translations {
		publishText(n, "title and description in "+t.Language, translationParts[t.Language], verb+" the same title and, in a second update,", t.Description, mcp)
	}
	switch {
	case p.Preview != nil:
		n.KV("image", fmt.Sprintf("%s %s (%s)", verb, p.Preview.Path, render.Size(p.Preview.Size)))
	case p.First:
		n.KV("image", "none (the Mod has no About/Preview.png)")
	default:
		n.KV("image", "kept as it is on Steam")
	}
	if r.Note == "" {
		n.KV("change note", "empty")
	} else {
		publishText(n, "change note", "note", "added:", r.Note, mcp)
	}
}

// publishText shows a text's size and its first lines.
func publishText(n *render.Node, label, part, verb, text string, mcp bool) {
	c := n.KV(label, fmt.Sprintf("%s %d bytes", verb, len(text)))
	lines := textLines(text)
	publishLines(c, lines, 4, 400, publishArg(mcp, "show", part))
}

func publishList(n *render.Node, label string, lines []string, full string) {
	if len(lines) > 0 {
		publishLines(n.Section(label), lines, publishListLines, publishListBytes, full)
	}
}

// publishLines adds lines within both limits, then where the rest is.
func publishLines(n *render.Node, lines []string, maxLines, maxBytes int, full string) {
	for i, l := range lines {
		if i == maxLines || len(l) > maxBytes {
			n.Addf("… %d more (%s)", len(lines)-i, full)
			return
		}
		maxBytes -= len(l)
		n.Add(lineText(l))
	}
}
