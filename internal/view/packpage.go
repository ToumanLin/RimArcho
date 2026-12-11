package view

import (
	"errors"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// ---- Create a pack (16 §2.6) ----

// BuildStep is one of the four things building does, as the page says it.
type BuildStep struct {
	Key   string   `json:"key"` // check, trim, textures, lock, place: what a build's progress marks
	Title string   `json:"title"`
	Text  string   `json:"text"`
	Level string   `json:"level,omitempty"` // LevelWarn, LevelBad, LevelOff
	More  []string `json:"more,omitempty"`  // the problems, the mods that cannot be copied, …
	Needs bool     `json:"needs,omitempty"` // the step's problems are fixed on Can it run
	// Kind "textures": the step holds the textures choice (BuildPage.Tex); Go a page that
	// fixes it ("textures": the Texture optimisation page under Library, where todds is installed).
	Kind string `json:"kind,omitempty"`
	Go   string `json:"go,omitempty"`
}

// TexChoice is one value of the build's textures choice (view.PackTextureOptions).
type TexChoice struct {
	Value int    `json:"value"`
	Label string `json:"label"`
}

// PackTextureChoices are the values a pack's textures can take: off, preconvert (DDS at full
// size), resize at a percent of the size (10 §2).
func PackTextureChoices() []TexChoice {
	out := []TexChoice{{0, T("off: copy the PNGs")}, {100, T("pre-convert (full size)")}}
	for _, p := range []int{80, 75, 60, 50, 40, 25} {
		out = append(out, TexChoice{p, Tf("slim to %d%%", p)})
	}
	return out
}

// BuildPage is the build page: on the left the four steps, on the right the summary and
// the create button, which is disabled with Why when something stops the build (G14).
type BuildPage struct {
	Plan string `json:"plan"`
	Name string `json:"name"` // a free name to start from
	// The summary: environment, mods carried, size before → after, saves, location.
	Env    string      `json:"env"`
	Mods   int         `json:"mods"`
	Before string      `json:"before,omitempty"`
	After  string      `json:"after,omitempty"`
	Saves  string      `json:"saves"`
	Dir    string      `json:"dir"`
	Steps  []BuildStep `json:"steps"`
	Ok     bool        `json:"ok"`
	Why    string      `json:"why,omitempty"`     // why create is disabled
	ToNeed bool        `json:"toNeeds,omitempty"` // Why is fixed on Can it run
	ToGo   string      `json:"toGo,omitempty"`    // Why is fixed on that page ("textures")
	// Tex is the textures choice the page was measured with; TexChoices its values.
	Tex        int         `json:"tex"`
	TexChoices []TexChoice `json:"texChoices,omitempty"`
	// ToolOK: the DDS encoder is ready, whatever Tex is, so the page can let the player
	// pick another choice and create the pack without measuring it first (16 §2.6).
	ToolOK bool `json:"toolOk"`
}

// DefaultPackName is a free pack name for the plan: "<plan> <date>", then " 2", " 3".
func DefaultPackName(a *app.App, plan string) string {
	var b strings.Builder
	for _, r := range plan {
		if app.CheckPackName("a"+string(r)) == nil {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	base := strings.Join(strings.Fields(b.String()), " ")
	if base == "" || app.CheckPackName(base) != nil {
		base = "pack"
	}
	if r := []rune(base); len(r) > 50 {
		base = strings.TrimSpace(string(r[:50]))
	}
	base += " " + a.Now().In(a.Loc).Format("2006-01-02")
	name := base
	for i := 2; ; i++ {
		if _, err := a.ReadPack(name); err != nil && !exists(a, name) {
			return name
		}
		name = base + " " + strconv.Itoa(i)
	}
}

func exists(a *app.App, name string) bool {
	_, err := a.UnfinishedDir(name)
	return err == nil
}

// BuildPageOf turns a checked and measured plan into the page. It reads only the plan, so
// the window builds it without holding the app.
func BuildPageOf(pl *app.PackPlan, plan, envChip, packsDir string, tex int) *BuildPage {
	r := pl.R
	st := pl.St
	mm := st.GameMM()
	p := &BuildPage{Plan: plan, Env: envChip, Dir: packsDir, Saves: T("its own, empty the first time it starts"), Tex: tex, TexChoices: PackTextureChoices()}
	carried := 0
	if r.Pack != nil {
		for _, e := range r.Pack.Entries {
			if !e.Official {
				carried++
			}
		}
	} else {
		for _, e := range st.List {
			if m := st.Ix.ByID[e.Instance]; m == nil || m.Kind != source.Official {
				carried++
			}
		}
	}
	p.Mods = carried

	// 1 · check
	check := BuildStep{Key: "check", Title: T("check that it runs")}
	if n := len(r.Blockers); n > 0 {
		check.Level, check.Needs = LevelBad, true
		check.Text = Tf("%d problems still break the game; fix them first. The load order is sorted when the pack is created.", n)
		for i, b := range r.Blockers {
			if i == 8 {
				check.More = append(check.More, Tf("… %d more", n-8))
				break
			}
			if pkg, ok := strings.CutPrefix(b, "not installed: pkg:"); ok {
				b = Tf("the list has %s, but it is not installed", pkg)
			} else {
				b = Humanize(st, b)
			}
			check.More = append(check.More, b)
		}
		p.Why, p.ToNeed = Tf("fix %d problems first", n), true
	} else {
		check.Text = T("nothing breaks the game.") + sp() + Tf("The load order is sorted for the pack (%d moved); your list does not change.", r.Moved)
		if n := len(r.Mismatch); n > 0 {
			check.Level = LevelWarn
			check.Text += sp() + Tf("%d mods do not list game version %s: still in the pack, and may still work.", n, mm)
			for i, m := range r.Mismatch {
				if i == 6 {
					check.More = append(check.More, Tf("… %d more", n-6))
					break
				}
				check.More = append(check.More, Humanize(st, m))
			}
		}
	}

	// 2 · trim
	trim := BuildStep{Key: "trim", Title: T("leave out what is not used")}
	if r.Pack == nil {
		trim.Level, trim.Text = LevelOff, T("worked out once the problems are fixed")
	} else {
		withOld := 0
		for _, e := range r.Pack.Entries {
			if len(e.TrimmedDir) > 0 {
				withOld++
			}
		}
		switch {
		case r.KeepVersions:
			trim.Title = T("copy every mod whole")
			trim.Text = T("Every mod is copied whole, with its folders for other game versions.")
		case withOld > 0:
			trim.Text = Tf("Every mod stays; only what %s loads is copied: %d mods carry folders for other game versions, leaving them out saves %s.", mm, withOld, SizeText(r.Pack.Trimmed))
		default:
			trim.Text = Tf("Only what %s loads is kept; no mod carries folders for other game versions.", mm)
		}
		// converting textures needs room for the copy and the DDS at once (r.Peak)
		need, after := r.Need, r.Need
		if r.TexOptions != nil {
			need, after = max(r.Need, r.Peak), r.Final
		}
		switch {
		case r.Free >= 0 && r.Free < need+app.SpaceMargin:
			trim.Level = LevelBad
			trim.Text += sp() + Tf("Only %s free on %s: not enough.", SizeText(r.Free), driveOf(packsDir))
			p.Why = T("not enough free space")
		case r.Free >= 0 && r.Free-after < 10<<30:
			trim.Level = LevelWarn
			trim.Text += sp() + Tf("%s free on %s; %s left after.", SizeText(r.Free), driveOf(packsDir), SizeText(r.Free-after))
		}
		if len(r.CannotCopy) > 0 {
			trim.Level = LevelBad
			trim.Text += sp() + Tf("%d mods cannot be read.", len(r.CannotCopy))
			trim.More = append(trim.More, r.CannotCopy...)
			p.Why = Tf("%d mods cannot be read", len(r.CannotCopy))
		}
		p.Before, p.After = SizeText(r.Need+r.Pack.Trimmed), SizeText(after)
	}

	// 3 · lock the versions
	lock := BuildStep{Key: "lock", Title: T("lock the versions"), Text: Tf("Records what %d mods are now and copies them: Workshop updates no longer change the pack.", carried)}

	// 4 · put it in place
	place := BuildStep{Key: "place", Title: T("put it in place"), Text: Tf("Goes into RimArcho's packs folder, never the Workshop folder. It starts with its own saves and settings; the saves of %s are not touched.", plan)}
	t := textureStep(r, tex)
	if env.WaylithVersion(mm) {
		// 1.7 encodes PNGs itself; a DDS would be decoded and encoded again (10 §2)
		p.Tex, p.TexChoices = 0, nil
		t = BuildStep{Key: "textures", Title: T("textures"), Kind: "textures", Text: T("The PNGs are copied as they are: RimWorld 1.7 encodes them itself on the pack's first launch and keeps them in the pack's texture cache.")}
	}
	if t.Go != "" && p.Why == "" && len(r.Blockers) == 0 {
		p.Why, p.ToGo = T("install the DDS encoder (todds) first, or create it without converting textures"), t.Go
	}
	p.Steps = []BuildStep{check, trim, t, lock, place}
	p.Ok = p.Why == ""
	return p
}

// textureStep is the textures step (10 §2): the choice, and what it costs and
// saves (the PNGs converted, the pack's size after, the most the drive needs meanwhile).
func textureStep(r *app.PackBuild, tex int) BuildStep {
	s := BuildStep{Key: "textures", Title: T("textures"), Kind: "textures"}
	switch {
	case tex <= 0:
		s.Text = T("The PNGs are copied as they are. Converted to DDS the game loads faster and uses less video memory: pre-convert keeps their size, slim also shrinks them.")
		return s
	case r.Pack == nil:
		s.Level, s.Text = LevelOff, T("worked out once the problems are fixed")
		return s
	}
	e := r.TexEst
	if e.Files == 0 {
		s.Text = T("nothing to convert: the pack's mods have no PNG textures")
	} else {
		s.Text = Tf("%d PNG become DDS; the PNGs are not copied.", e.Files) + sp() +
			Tf("Video memory about %s → %s.", SizeText(e.VRAMBefore), SizeText(e.VRAMAfter)) + sp() +
			Tf("The pack is about %s after, up to %s while converting.", SizeText(r.Final), SizeText(r.Peak))
		if r.TexSkipped > 0 {
			s.More = append(s.More, Tf("%d keep their PNG (a DDS or another format of the same name)", r.TexSkipped))
		}
		if r.Final > r.Need {
			s.Level = LevelWarn
			s.More = append(s.More, T("the pack grows: DDS take more disk than PNG"))
		}
	}
	if t := r.Tool; t != nil && t.Err != "" {
		s.Level, s.Go = LevelBad, "textures"
		msg := T("the DDS encoder (todds) is not installed: install it in Library > Texture optimisation")
		if t.Path != "" {
			msg = t.Err
		}
		s.More = append([]string{msg}, s.More...)
	}
	return s
}

// ---- one pack (16 §2.7) ----

// PackPageEntry is one mod of a pack's page.
type PackPageEntry struct {
	Key   string `json:"key"` // package and pack folder, independent of load order
	Name  string `json:"name"`
	Order int    `json:"order"`
	Bytes int64  `json:"bytes"`
	Size  string `json:"size,omitempty"`
	Note  string `json:"note,omitempty"` // "from the game", the version folders left out
}

// PackPage is a pack's own page: what it is, and its mods in load order.
type PackPage struct {
	Name     string          `json:"name"`
	Facts    []string        `json:"facts"` // "42 mods  1.2 GB", "runs on 1.6", "built Oct 20 in main", "played …"
	Dir      string          `json:"dir"`
	Mods     []PackPageEntry `json:"mods"`
	Exported string          `json:"exportDir"` // where export offers to write
	Check    *app.PackCheck  `json:"check"`
	// Warns: the check found what the player may ignore for this pack (the launch goes past
	// it either way, 09 §2, 10 §3); the page offers "do not warn about this pack again".
	Warns bool `json:"warns,omitempty"`
	// Warnings: what a launch of it now would go past besides the check (a version in the
	// way, a copy the game would not load, a broken game link), from a dry run.
	Warnings []string `json:"warnings,omitempty"`
	// Moves: the folders in the way that can move into the lock library first (10 §3), for
	// "move into the backup library and play": the first fix of a version in the way.
	Moves []string `json:"moves,omitempty"`
	// Unchecked: why what a launch would go past is not known now (a game running, say):
	// the page says so rather than showing no warnings.
	Unchecked string `json:"unchecked,omitempty"`
}

// BuildPackPage reads a pack for its page.
func BuildPackPage(a *app.App, name string) (*PackPage, error) {
	ps, _, err := packsOfCurrent(a)
	if err != nil {
		return nil, err
	}
	var p *app.PackInfo
	for _, x := range ps {
		if x.Name == name {
			p = x
		}
	}
	if p == nil { // another game's pack, opened from its page: its size and last play all the same
		if all, err := a.Packs(); err == nil {
			for _, x := range all {
				if x.Name == name {
					p = x
				}
			}
		}
	}
	if p == nil {
		pk, err := a.ReadPack(name)
		if err != nil {
			return nil, err
		}
		if pk.Light {
			return nil, errors.New(Tf("%s is a list without files, not a pack", name))
		}
		p = &app.PackInfo{Pack: pk}
	}
	pg := &PackPage{Name: p.Name, Dir: p.Dir, Exported: DefaultExportDir()}
	e, _ := a.Env() // no game chosen yet: CheckPack says so instead of failing the page
	pg.Check = PackCheckOf(a.PackCheckUnignored(p.Name, a.CheckPack(p.Pack, e, nil)))
	for _, it := range pg.Check.Items {
		pg.Warns = pg.Warns || it.Level == finding.Error || it.Level == finding.Warning
	}
	// what a launch would go past besides the check, and the moves that would avoid it
	if r, err := a.LaunchPackWith(p.Name, true, false); err == nil {
		for _, w := range r.Warnings {
			if w.Kind != app.WarnPackCheck {
				pg.Warnings = append(pg.Warnings, warningText(w))
			}
		}
		pg.Warns = pg.Warns || len(pg.Warnings) > 0
		if r, err := a.LaunchPackWith(p.Name, true, true); err == nil && len(r.Moved) > 0 {
			pg.Moves = MoveLines(&app.DuplicatesError{Moves: r.Moved})
		}
	} else {
		// the reason in the interface language, not the CLI's "launch blocked: …" (1.1.9 VM round)
		why := RefusalLines(Humanize(nil, err.Error()))[0]
		var running *app.GameRunningError
		if errors.As(err, &running) {
			why = T("a game is already running")
		}
		pg.Unchecked = Tf("what a launch would go past is not known now: %s", why)
	}
	carried := 0
	for _, e := range p.Entries {
		if !e.Official {
			carried++
		}
	}
	pg.Facts = append(pg.Facts, Tf("%d mods  %s", carried, SizeText(p.Bytes)))
	if v := PackVersions(a, p.Pack); v != "" {
		pg.Facts = append(pg.Facts, Tf("runs on %s", v))
	}
	built := Tf("created %s", ShortDate(p.Created))
	if p.Env != "" {
		built += "  " + p.Env
	}
	pg.Facts = append(pg.Facts, built)
	if p.Revision > 1 {
		pg.Facts = append(pg.Facts, Tf("revision %d", p.Revision))
	}
	if n := p.Settings.Mods(); n > 0 {
		pg.Facts = append(pg.Facts, Tf("Mod options of %d mods", n))
	}
	if p.LastPlayed.IsZero() {
		pg.Facts = append(pg.Facts, T("never played"))
	} else {
		pg.Facts = append(pg.Facts, Tf("played %s", ShortDate(p.LastPlayed)))
	}
	for i, e := range p.Entries {
		r := PackPageEntry{Key: strconv.Quote(e.PackageID) + "/" + strconv.Quote(e.Folder), Name: e.Name, Order: i + 1, Bytes: e.Bytes}
		switch {
		case e.Official:
			r.Note = T("from the game")
		default:
			r.Size = SizeText(e.Bytes)
			if len(e.TrimmedDir) > 0 {
				r.Note = Tf("left out %s", strings.Join(e.TrimmedDir, ", "))
			}
		}
		pg.Mods = append(pg.Mods, r)
	}
	return pg, nil
}

func packsOfCurrent(a *app.App) ([]*app.PackInfo, int, error) {
	e, err := a.Env()
	if err != nil {
		return nil, 0, err
	}
	return a.PacksOf(e)
}

// sp joins two sentences: a space in English, nothing after a Chinese or Japanese full stop.
func sp() string {
	if strings.HasPrefix(Lang(), "zh") || Lang() == "ja" {
		return ""
	}
	return " "
}

// IgnorePack stops the pack's warnings, in one press and without a question (16 §2.5):
// what its check finds and what a launch of it would warn about. Settings › ignored
// warnings lists them, each with restore.
func IgnorePack(a *app.App, name string) (string, error) {
	n, err := a.IgnorePackCheck(name)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return T("nothing to ignore"), nil
	}
	return T("ignored until the pack or the game changes"), nil
}
