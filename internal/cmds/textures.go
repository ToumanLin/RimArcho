package cmds

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/textures"
)

// Texture optimisation (10 §2): the DDS of mods' PNGs, written next to them. The game loads the DDS in
// their place; the PNGs stay. Packs convert their own copies (pack build --textures).
func init() {
	// an existing todds (a folder or the program, e.g. RimSort's); "" is RimArcho's own copy
	freeKeys["textures.todds"] = struct {
		def   string
		check func(string) error
	}{"", func(v string) error {
		if v == "" {
			return nil
		}
		if !filepath.IsAbs(v) {
			return fmt.Errorf("textures.todds must be an absolute path")
		}
		if textures.FindTodds(v) == "" {
			return fmt.Errorf("no todds program at %s", v)
		}
		return nil
	}}
	dry := Flag{Name: "dry-run", Help: "show what would happen"}
	scope := []Flag{{Name: "plan", Help: "the current plan's mods"}, {Name: "all", Help: "every installed mod"}}
	scale := Flag{Name: "scale", Value: "<percent>", Help: "scale textures down (20 25 40 50 60 75 80); a texture never goes below 128 px or off a multiple of 4, masks (_m) stay full size"}
	register(&Command{Name: "textures status", Args: "[<mod>...]", Summary: "PNG textures, the DDS RimArcho made (and stale ones), and what converting them would take and save", MaxArgs: -1, Run: readsStored(texStatusCmd),
		Flags: append(slices.Clone(scope), scale)})
	register(&Command{Name: "textures optimize", Args: "[<mod>...]", Summary: "write the DDS of mods' PNG textures next to them (the game loads them instead; the PNGs stay)", MaxArgs: -1, Run: texOptimizeCmd,
		Flags: append(slices.Clone(scope), scale,
			Flag{Name: "force", Help: "convert again the textures that are up to date"},
			Flag{Name: "no-mipmaps", Help: "no mipmaps (not recommended: textures shimmer when zoomed out)"}, dry)})
	register(&Command{Name: "textures clean", Args: "[<mod>...]", Summary: "delete the DDS RimArcho wrote (only those; the game goes back to the PNGs)", MaxArgs: -1, Run: texCleanCmd,
		Flags: append(slices.Clone(scope), dry)})
	register(&Command{Name: "textures cache", Summary: "RimWorld 1.7's own texture cache: its size in each data folder (Game Configs, packs, test runs), and what cleaning up would delete", MaxArgs: 0, Run: texCacheCmd})
	register(&Command{Name: "textures cache clean", Summary: "move the texture caches of packs and Game Configs that are gone and the old cache versions an update left to the recycle bin (nothing the game uses)", MaxArgs: 0, Run: texCacheCleanCmd,
		Flags: []Flag{{Name: "tests", Help: "the test runs' caches instead (the next test run fills them again)"}, dry}})
	toolSummary := "the DDS encoder (todds): where it is, or --install to download it"
	installHelp := "download todds " + textures.ToddsVersion + " from its GitHub release into RimArcho's own folder"
	if textures.ToddsZipURL == "" {
		toolSummary = "locate the native DDS encoder (todds) on PATH or at textures.todds"
		installHelp = "automatic installation is unavailable; provide a native todds via PATH or textures.todds"
	}
	register(&Command{Name: "textures tool", Summary: toolSummary, MaxArgs: 0, Run: texToolCmd,
		Flags: []Flag{{Name: "install", Help: installHelp}}})
}

// game17Note says why 1.7 gets no conversion (10 §2).
const game17Note = "the game encodes PNG textures itself, picks each one's format and keeps the result in its texture cache (archo textures cache); a DDS next to a PNG skips that, so RimArcho converts nothing for 1.7; archo textures clean --all takes back the DDS it made earlier"

// textureOptions reads --scale (or --texture-scale) and --no-mipmaps.
func textureOptions(a *Args) (textures.Options, error) {
	var o textures.Options
	s := a.Str("scale")
	if s == "" {
		s = a.Str("texture-scale")
	}
	if s != "" {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "%"))
		if err != nil || !slices.Contains(textures.ScaleSteps, n) {
			return o, &UsageError{Msg: fmt.Sprintf("scale %q: one of %s (percent)", s, joinInts(textures.ScaleSteps))}
		}
		o.Scale = n
	}
	o.NoMips = a.Bool("no-mipmaps")
	return o.Normal(), nil
}

func joinInts(ns []int) string {
	s := make([]string, len(ns))
	for i, n := range ns {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, " ")
}

func texScope(a *Args) (string, error) {
	switch {
	case a.Bool("plan") && a.Bool("all"):
		return "", &UsageError{Msg: "--plan or --all, not both"}
	case a.Bool("all"):
		return app.TexAll, nil
	case a.Bool("plan"):
		return app.TexPlan, nil
	case len(a.Pos) == 0:
		return "", &UsageError{Msg: "name the mods, or use --plan or --all (" + commentHint + ")"}
	}
	return app.TexRefs, nil
}

// TextureProgressLine is a run's progress line; ParseTextureProgress reads it back (the
// window runs `textures optimize` as a child and follows these lines).
func TextureProgressLine(p app.TextureProgress) string {
	return fmt.Sprintf("progress: textures %d/%d · mods %d/%d · bytes %d · %s", p.Files, p.FilesTotal, p.Mods, p.ModsTotal, p.Bytes, p.Mod)
}

var texProgressRe = regexp.MustCompile(`^progress: textures (\d+)/(\d+) · mods (\d+)/(\d+) · bytes (\d+) · (.*)$`)

// ParseTextureProgress reads a progress line (ok false: not one).
func ParseTextureProgress(l string) (app.TextureProgress, bool) {
	m := texProgressRe.FindStringSubmatch(strings.TrimSpace(l))
	if m == nil {
		return app.TextureProgress{}, false
	}
	n := func(s string) int { v, _ := strconv.Atoi(s); return v }
	b, _ := strconv.ParseInt(m[5], 10, 64)
	return app.TextureProgress{Files: n(m[1]), FilesTotal: n(m[2]), Mods: n(m[3]), ModsTotal: n(m[4]), Bytes: b, Mod: m[6]}, true
}

// TextureEstimateLine is an estimate in one line (also the interfaces' wording, in English).
func TextureEstimateLine(e textures.Estimate) string {
	return fmt.Sprintf("%d PNGs (%s) → about %s of DDS; video memory about %s → %s", e.Files, mb(e.PNGBytes), mb(e.DDSBytes), mb(e.VRAMBefore), mb(e.VRAMAfter))
}

func texStatusCmd(c *Ctx, a *Args) (*render.Doc, error) {
	sc, err := texScope(a)
	if err != nil {
		return nil, err
	}
	o, err := textureOptions(a)
	if err != nil {
		return nil, err
	}
	r, err := c.App.TextureStatus(a.Pos, sc, o)
	if err != nil {
		return nil, err
	}
	png, pngBytes, ours, oursBytes, stale := r.Totals()
	d, root := render.New(fmt.Sprintf("textures of %d mods: %d PNGs (%s); %d DDS made by RimArcho (%s)", len(r.Mods), png, mb(pngBytes), ours, mb(oursBytes)))
	game17 := c.App.GameEncodesTextures()
	if game17 { // nothing to convert: no encoder, estimate or plan (10 §2)
		root.KV("RimWorld 1.7", game17Note)
	} else {
		texToolLine(root, r.Tool)
		root.KV(app.TextureLabel(o), TextureEstimateLine(r.Est))
	}
	if stale > 0 {
		root.KV("stale", fmt.Sprintf("%d DDS whose PNG changed or is gone: the game may show the old texture", stale))
	}
	n := root.Add("mods:")
	for _, m := range r.Mods {
		if m.PNG == 0 && m.Ours == 0 && m.Foreign == 0 && m.Err == "" {
			continue
		}
		line := fmt.Sprintf("%s %s: %d PNGs (%s)", m.Ref, m.Mod.DisplayName(), m.PNG, mb(m.PNGBytes))
		if m.Ours > 0 {
			line += fmt.Sprintf(", %d DDS by RimArcho (%s)", m.Ours, mb(m.OursSize))
		}
		if m.Stale+m.Orphans > 0 {
			line += fmt.Sprintf(", %d stale", m.Stale+m.Orphans)
		}
		if m.Foreign > 0 {
			line += fmt.Sprintf(", %d DDS of its own", m.Foreign)
		}
		if m.Plan != nil && m.Plan.Est.Files > 0 && !game17 {
			line += fmt.Sprintf("; %d to convert (about %s)", m.Plan.Est.Files, mb(m.Plan.Est.DDSBytes))
		}
		if m.Err != "" {
			line += "; " + m.Err
		}
		n.Add(line)
	}
	n.Truncate(render.DefaultLimit, "")
	if len(n.Children) == 0 {
		n.Line = "mods: none with textures"
	}
	switch {
	case game17 && ours > 0:
		d.AddNext("archo textures clean " + texArgs(a) + " --dry-run")
	case !game17 && r.Est.Files > 0:
		d.AddNext("archo textures optimize " + texArgs(a) + " --dry-run")
	}
	return d, nil
}

// texArgs repeats the command's mods and scope for the next step.
func texArgs(a *Args) string {
	var parts []string
	for _, p := range a.Pos {
		parts = append(parts, quoteArg(p))
	}
	if a.Bool("plan") {
		parts = append(parts, "--plan")
	}
	if a.Bool("all") {
		parts = append(parts, "--all")
	}
	if s := a.Str("scale"); s != "" {
		parts = append(parts, "--scale", s)
	}
	return strings.Join(parts, " ")
}

func texToolLine(root *render.Node, t *app.TextureTool) {
	if t == nil {
		return
	}
	if t.Err != "" {
		root.KV("encoder", t.Err)
		return
	}
	root.KV("encoder", fmt.Sprintf("todds %s (%s)", t.Version, t.Path))
}

func texSkippedMods(root *render.Node, r *app.TextureReport) {
	var skipped []*app.TextureMod
	for _, m := range r.Mods {
		if m.Err != "" {
			skipped = append(skipped, m)
		}
	}
	if len(skipped) == 0 {
		return
	}
	n := root.KV("skipped mods", strconv.Itoa(len(skipped)))
	for _, m := range skipped {
		n.Addf("%s: %s", m.Mod.DisplayName(), m.Err)
	}
	n.Truncate(render.DefaultLimit, "")
}

func texOptimizeCmd(c *Ctx, a *Args) (*render.Doc, error) {
	sc, err := texScope(a)
	if err != nil {
		return nil, err
	}
	o, err := textureOptions(a)
	if err != nil {
		return nil, err
	}
	run := app.TextureRun{Ctx: app.StopOnStdin(c.Context), Refs: a.Pos, Scope: sc, Options: o, Force: a.Bool("force"), DryRun: a.Bool("dry-run")}
	if Progress != nil {
		run.Progress = func(p app.TextureProgress) {
			Progress(TextureProgressLine(p))
		}
	}
	r, err := c.App.OptimizeTextures(run)
	if err != nil {
		if errors.Is(err, app.ErrNoTodds) {
			return nil, fmt.Errorf("%w (%s)", err, textures.ToddsHome)
		}
		return nil, err
	}
	if r.DryRun && c.App.GameEncodesTextures() { // the real run is refused (10 §2)
		d, root := render.New("textures optimize: RimWorld 1.7 converts nothing")
		root.KV("RimWorld 1.7", game17Note)
		return d, nil
	}
	if r.DryRun {
		d, root := render.New(fmt.Sprintf("textures optimize: dry run, nothing written (%s)", app.TextureLabel(o)))
		texToolLine(root, r.Tool)
		root.KV("convert", TextureEstimateLine(r.Est))
		texSkippedMods(root, r)
		skipped := map[string]int{}
		for _, m := range r.Mods {
			if m.Plan != nil {
				for k, v := range m.Plan.Skipped {
					skipped[k] += v
				}
			}
		}
		if n := skipped[textures.SkipFresh]; n > 0 {
			root.KV("up to date", fmt.Sprintf("%d (--force converts them again)", n))
		}
		if n := skipped[textures.SkipOwnDDS] + skipped[textures.SkipOtherFmt]; n > 0 {
			root.KV("left alone", fmt.Sprintf("%d PNGs that share a name with a DDS of the mod's own or another format", n))
		}
		root.KV("writes", "a .dds next to each PNG, in the mods' folders; the PNGs stay; archo textures clean takes them back")
		if r.Est.Files > 0 {
			d.AddNext("archo textures optimize " + texArgs(a))
		}
		return d, nil
	}
	head := fmt.Sprintf("converted %d textures to DDS (%s written)", r.Converted, mb(r.Written))
	if r.Stopped && r.Incomplete < 0 {
		head = "stopped"
	} else if r.Stopped {
		head = fmt.Sprintf("stopped: %d textures converted, %d not", r.Converted, r.Incomplete)
	}
	d, root := render.New(head)
	texSkippedMods(root, r)
	if r.Removed > 0 {
		root.KV("removed", fmt.Sprintf("%d DDS whose PNG is gone, or whose name failed in another folder", r.Removed))
	}
	if r.FailedCount > 0 {
		n := root.KV("failed", fmt.Sprintf("%d (they keep their PNG)", r.FailedCount))
		shown := min(10, len(r.Failed))
		for _, f := range r.Failed[:shown] {
			n.Addf("%s: %s: %s", f.Mod, f.Rel, f.Err)
		}
		if r.FailedCount > shown {
			n.Addf("… %d more", r.FailedCount-shown)
		}
	}
	return d, nil
}

func texCleanCmd(c *Ctx, a *Args) (*render.Doc, error) {
	sc, err := texScope(a)
	if err != nil {
		return nil, err
	}
	r, err := c.App.CleanTextures(a.Pos, sc, a.Bool("dry-run"))
	if err != nil {
		return nil, err
	}
	head := fmt.Sprintf("deleted %d DDS RimArcho wrote (%s)", r.Files, mb(r.Bytes))
	if r.Left == 0 {
		head += "; the game uses the PNGs again"
	}
	if r.DryRun {
		head = fmt.Sprintf("textures clean: dry run, would delete %d DDS (%s)", r.Files, mb(r.Bytes))
	}
	d, root := render.New(head)
	for _, m := range r.Mods {
		if m.Files > 0 {
			who := m.Name
			if m.Ref != "" && m.Ref != m.Name { // a ref can be the name itself
				who = m.Ref + " " + m.Name
			}
			root.Addf("%s: %d (%s)", who, m.Files, mb(m.Bytes))
		}
	}
	root.Truncate(render.DefaultLimit, "")
	if r.Left > 0 {
		root.KV("left", fmt.Sprintf("%d files changed since RimArcho wrote them: forgotten, not deleted", r.Left))
	}
	if r.DryRun && r.Files > 0 {
		d.AddNext("archo textures clean " + texArgs(a))
	}
	return d, nil
}

func texToolCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if a.Bool("install") {
		if !c.App.ToddsDownloadable() {
			return nil, app.ErrNoTodds
		}
		o := c.App.OfferTodds()
		if Progress != nil {
			Progress(fmt.Sprintf("progress: downloading todds %s (%s) from %s", o.Version, mb(o.Bytes), o.URL))
		}
		exe, err := c.App.InstallTodds()
		if err != nil {
			return nil, err
		}
		d, root := render.New("installed todds " + textures.ToddsVersion)
		root.KV("program", exe)
		root.KV("licence", "MPL-2.0, "+textures.ToddsHome)
		return d, nil
	}
	t := c.App.TextureTool()
	d, root := render.New("the DDS encoder")
	texToolLine(root, t)
	if t.Err != "" && c.App.ToddsDownloadable() {
		o := c.App.OfferTodds()
		root.KV("download", fmt.Sprintf("todds %s, %s, from %s into %s", o.Version, mb(o.Bytes), o.URL, o.Dir))
		d.AddNext("archo textures tool --install")
	}
	return d, nil
}

func texCacheCmd(c *Ctx, a *Args) (*render.Doc, error) { return texCache(c, false, false, false) }

func texCacheCleanCmd(c *Ctx, a *Args) (*render.Doc, error) {
	return texCache(c, true, a.Bool("dry-run"), a.Bool("tests"))
}

func texCache(c *Ctx, clean, dry, tests bool) (*render.Doc, error) {
	var r *app.TextureCacheReport
	var err error
	switch {
	case clean && tests:
		r, err = c.App.CleanTestTextureCaches(dry)
	case clean:
		r, err = c.App.CleanTextureCaches(dry)
	default:
		r, err = c.App.TextureCaches()
	}
	if r == nil {
		return nil, err
	}
	head := fmt.Sprintf("RimWorld 1.7's texture cache: %s in %d data folders", mb(r.Bytes), countCaches(r))
	of, flag, removes := "texture cache the game no longer uses", "", r.Clean
	if tests {
		of, flag, removes = "the test runs' texture cache", " --tests", r.Tests
	}
	switch {
	case clean && dry:
		head = fmt.Sprintf("textures cache clean: dry run, would move %s to the recycle bin", mb(removes))
	case clean:
		head = fmt.Sprintf("moved %s of %s to the recycle bin", mb(r.Removed), of)
	}
	d, root := render.New(head)
	for _, f := range r.Folders {
		line := fmt.Sprintf("%s %s: ", texCacheKind(f.Kind), f.Name)
		switch {
		case f.Err != nil:
			line += f.Err.Error()
		case f.Cache == nil && f.Bakes:
			line += "none yet: the first launch encodes every texture"
		case f.Cache == nil:
			line += "none"
		default:
			line += mb(f.Cache.Bytes)
			if f.Kind == app.CacheGone {
				line += " (cleaned up)"
			} else if old := f.Cache.OldBytes(); old > 0 {
				line += fmt.Sprintf(", of which %s old versions (cleaned up)", mb(old))
			}
			if f.Bakes {
				line += "; the first launch encodes every texture"
			}
		}
		root.KV(line, f.Data)
	}
	root.Truncate(render.DefaultLimit, "")
	if len(r.Folders) == 0 {
		root.Add("no data folder has one (RimWorld 1.6 has no texture cache)")
	}
	if !clean && r.Clean > 0 {
		root.KV("clean up", mb(r.Clean)+" the game no longer uses")
		d.AddNext("archo textures cache clean --dry-run")
	}
	if !clean && r.Tests > 0 {
		root.KV("test runs", mb(r.Tests)+", taken only with --tests; the next test run fills them again")
		d.AddNext("archo textures cache clean --tests --dry-run")
	}
	if clean && dry && removes > 0 {
		d.AddNext("archo textures cache clean" + flag)
	}
	return d, err
}

func countCaches(r *app.TextureCacheReport) int {
	n := 0
	for _, f := range r.Folders {
		if f.Cache != nil {
			n++
		}
	}
	return n
}

func texCacheKind(k string) string {
	switch k {
	case app.CachePack:
		return "pack"
	case app.CacheTest:
		return "test runs"
	case app.CacheGone:
		return "gone"
	}
	return "Game Config"
}
