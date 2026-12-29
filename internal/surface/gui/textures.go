//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/textures"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Texture optimisation (10 §2, 16 §2.13): its page, and the runs of Mod library's optimise textures. A run takes
// minutes, so it is an `archo textures optimize` child, like a scan: the window keeps
// working, and "textures" events carry its progress (TextureEvent) and its end.

// TextureEvent is a run as it goes.
type TextureEvent struct {
	Text  string  `json:"text"`
	Frac  float64 `json:"frac"`
	Done  bool    `json:"done,omitempty"`
	Ok    bool    `json:"ok,omitempty"`
	Error string  `json:"error,omitempty"`
}

// TexturePage is the page with the run going on, if any.
type TexturePage struct {
	*view.TexturePage
	Target  string        `json:"target,omitempty"`
	Request uint64        `json:"request"`
	Error   string        `json:"error,omitempty"`
	Running *TextureEvent `json:"running,omitempty"`
}

type textureMeasurement struct {
	mu      sync.Mutex
	request uint64
	target  string
	page    *view.TexturePage
	err     string
}

// textureSelection binds a confirmation to the Game Config and list the page
// read. The child and cleanup session use explicit names even for the current list.
type textureSelection struct{ key, env, plan string }

func selectTextures(a *app.App, scope, expected string) (textureSelection, error) {
	st, err := a.Loadout()
	if err != nil {
		return textureSelection{}, err
	}
	e := st.Ix.Env
	sel := textureSelection{key: e.ID, env: e.Name}
	if scope == app.TexPlan {
		sel.key += fmt.Sprintf("/%d", st.Plan.ID)
		sel.plan = st.Plan.Name
	} else if scope == app.TexAll {
		// On 1.7 the only removal covers all Mods, even from the list page.
		expected, _, _ = strings.Cut(expected, "/")
	}
	if expected != "" && expected != sel.key {
		return textureSelection{}, errors.New(view.T("The list changed since the preview. Look at it again."))
	}
	return sel, nil
}

// Pin only a detached session, never the editor.
func (sel textureSelection) pin(a *app.App) {
	a.EnvName = sel.env
	if sel.plan != "" {
		a.OpenPlan, a.PlanName = 0, sel.plan
	}
}

// TexturesInfo is the page without reading a texture: the encoder and the scope's mods.
// The page opens with it and changing a choice asks only this; Textures reads the textures
// when the player asks (16 §2.13).
func (s *API) TexturesInfo(scope string, scale int) (*TexturePage, error) {
	return join(&s.flight, fmt.Sprint("TexturesInfo|", scope, "|", scale), func() (*TexturePage, error) { return s.texturesInfoRead(scope, scale) })
}

func (s *API) texturesInfoRead(scope string, scale int) (*TexturePage, error) {
	if scope != app.TexAll {
		scope = app.TexPlan
	}
	a, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer a.Close()
	sel, err := selectTextures(a, scope, "")
	if err != nil {
		return nil, err
	}
	sel.pin(a)
	targets, err := a.TextureTargets(nil, scope)
	if err != nil {
		return nil, err
	}
	p := view.TexturePageInfo(a, scope, scale, a.TextureTool(), len(targets))
	out := &TexturePage{TexturePage: p, Target: sel.key}
	s.mu.Lock()
	if s.busy["textures"] {
		ev := s.texLast
		out.Running = &ev
	}
	s.mu.Unlock()
	return out, nil
}

// Textures returns choices immediately; disk reads run in the background (16 §3.1).
func (s *API) Textures(scope string, scale int) (*TexturePage, error) {
	if scope != app.TexAll {
		scope = app.TexPlan
	}
	m := &s.texMeasure
	m.mu.Lock()
	defer m.mu.Unlock()
	ctx, cancel := s.beginTextureRead()
	m.request++
	m.target = ""
	m.page, m.err = view.TexturePageLoading(scope, scale), ""
	request := m.request
	go func() {
		defer cancel()
		s.measureTextures(ctx, request, scope, scale)
	}()
	return s.textureSnapshot(), nil
}

// TextureMeasure polls only the current request; previous options have no result (16 §3.1).
func (s *API) TextureMeasure(request uint64) *TexturePage {
	s.texMeasure.mu.Lock()
	defer s.texMeasure.mu.Unlock()
	if request != s.texMeasure.request || s.texMeasure.page == nil {
		return nil
	}
	return s.textureSnapshot()
}

// textureSnapshot copies mutable rows with texMeasure.mu held.
func (s *API) textureSnapshot() *TexturePage {
	m := &s.texMeasure
	p := *m.page
	p.Rows = append([]view.TextureRow(nil), p.Rows...)
	out := &TexturePage{TexturePage: &p, Request: m.request, Error: m.err, Target: m.target}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy["textures"] {
		ev := s.texLast
		out.Running = &ev
	}
	return out
}

// publishTextureMeasure also guards the final write after a cancelled disk read (16 §3.1).
func (s *API) publishTextureMeasure(ctx context.Context, request uint64, update func(*textureMeasurement)) {
	m := &s.texMeasure
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() == nil && request == m.request {
		update(m)
	}
}

// settleTextureMeasure ends Loading for a read cancelled by leaving the page or closing:
// publishTextureMeasure drops its writes, and a Loading page keeps maintenance waiting
// (maintenanceSnapshot). A newer request owns the page and is left alone.
func (s *API) settleTextureMeasure(ctx context.Context, request uint64) {
	if ctx.Err() == nil {
		return
	}
	m := &s.texMeasure
	m.mu.Lock()
	defer m.mu.Unlock()
	if request == m.request && m.page != nil {
		m.page.Loading = false
	}
}

func (s *API) measureTextures(ctx context.Context, request uint64, scope string, scale int) {
	defer s.free.soon()
	defer s.settleTextureMeasure(ctx, request)
	s.texRead.mu.Lock()
	defer s.texRead.mu.Unlock()
	defer s.retainReader(&s.texRead)
	if ctx.Err() != nil {
		return
	}
	fail := func(err error) {
		s.publishTextureMeasure(ctx, request, func(m *textureMeasurement) {
			m.page.Loading, m.err = false, view.Humanize(nil, err.Error())
		})
	}
	r, target, targets, err := s.textureSession(scope)
	if err != nil {
		fail(err)
		return
	}
	rows := make([]view.TextureRow, 0, len(targets))
	index := make(map[string]int, len(targets))
	for _, target := range targets {
		index[target.Ref] = len(rows)
		rows = append(rows, view.TextureRow{Ref: target.Ref, Name: target.Mod.DisplayName(), Pending: true})
	}
	s.publishTextureMeasure(ctx, request, func(m *textureMeasurement) {
		m.target = target
		m.page.Mods, m.page.Rows = len(targets), rows
	})
	report, err := r.TextureSummaryProgress(ctx, targets, textures.Options{Scale: scale}, func(mod *app.TextureMod) {
		row := view.TextureRowOf(mod)
		s.publishTextureMeasure(ctx, request, func(m *textureMeasurement) {
			m.page.Rows[index[mod.Ref]] = row
		})
	})
	if err != nil {
		fail(err)
		return
	}
	p := view.TexturePageReport(r, report, scope)
	s.publishTextureMeasure(ctx, request, func(m *textureMeasurement) { m.page = p })
}

// TexturesInstall downloads todds; the page asked the player first (source, size, folder).
func (s *API) TexturesInstall() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return settingQueued(s.queueSettingTaskLocked(view.TaskTodds, nil, "")), nil
}

// TexturesRun starts converting: the mods refs (Mod library's selection), else scope "plan" or
// "all"; scale a percent (100: full size). One run at a time.
func (s *API) TexturesRun(scope string, scale int, refs []string, target string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy["textures"] {
		return "", errors.New(view.T("Textures are being converted. Wait for it to finish, or stop it"))
	}
	if g, err := s.a.RunningGame(); err != nil {
		return "", err
	} else if g != nil {
		return "", errors.New(view.T("Close the game first. It may be reading the textures."))
	}
	sel, err := selectTextures(s.a, scope, target)
	if err != nil {
		return "", err
	}
	args := []string{"textures", "optimize"}
	switch {
	case len(refs) > 0:
		args = append(args, refs...)
	case scope == "all":
		args = append(args, "--all")
	default:
		args = append(args, "--plan")
	}
	if scale > 0 && scale < 100 {
		args = append(args, "--scale", strconv.Itoa(scale))
	}
	args = append(args, "--env", sel.env)
	if sel.plan != "" {
		args = append(args, "--open-plan", sel.plan)
	}
	ctx, stop := context.WithCancel(context.Background())
	s.texStop = stop
	run := s.TexRunner
	if run == nil {
		home, exe := s.a.Home, s.Exe
		run = func(args []string, progress func(string)) ([]string, error) {
			return app.ChildArcho(ctx, exe, home, args, progress)
		}
	}
	s.busy["textures"] = true
	s.texLast = TextureEvent{Text: view.T("Converting textures")}
	obj := view.T("the current plan")
	switch {
	case len(refs) > 0:
		obj = view.Tf("%d mods", len(refs))
	case scope == "all":
		obj = view.T("Every installed mod")
	}
	task := s.beginSelf(view.TaskTextures, obj, func() error { stop(); return nil })
	go s.watchTextures(task, obj, args, run)
	return view.T("Converting textures") + "  " + view.T("Continues in the background"), nil
}

var (
	texDoneRe    = regexp.MustCompile(`^converted (\d+) textures to DDS \((.+) written\)$`)
	texStoppedRe = regexp.MustCompile(`^stopped: (\d+) textures converted, (\d+) not$`)
	texFailedRe  = regexp.MustCompile(`^failed: (\d+) `)
)

func (s *API) watchTextures(task, obj string, args []string, run func([]string, func(string)) ([]string, error)) {
	lines, err := run(args, func(l string) {
		p, ok := cmds.ParseTextureProgress(l)
		if !ok {
			return
		}
		ev := TextureEvent{Text: view.TextureProgressText(p)}
		if p.FilesTotal > 0 {
			ev.Frac = float64(p.Files) / float64(p.FilesTotal)
		}
		s.mu.Lock()
		s.texLast = ev
		s.mu.Unlock()
		s.tasks.Update(task, func(t *app.Task) { t.Frac, t.Phase = ev.Frac, ev.Text })
		s.send("textures", ev)
	})
	stopped := false
	ev := TextureEvent{Done: true, Ok: err == nil, Frac: 1}
	if err != nil {
		ev.Error = failedText(view.TaskTextures, obj, view.Humanize(nil, err.Error()))
	} else {
		ev.Text, stopped = textureDoneText(lines)
	}
	s.mu.Lock()
	s.texStop()
	s.texStop = nil
	s.busy["textures"], s.lib, s.needs, s.board = false, nil, nil, nil
	s.mu.Unlock()
	switch {
	case err != nil:
		s.endSelf(task, err, "")
	case stopped:
		s.tasks.Finish(task, app.TaskStopped, ev.Text)
	default:
		s.endSelf(task, nil, ev.Text)
	}
	s.send("textures", ev)
}

// textureDoneText is the run's last word in the interface's language.
func textureDoneText(lines []string) (string, bool) {
	stopped := false
	out := view.T("Done")
	failed, skipped := 0, 0
	for _, l := range lines {
		if n, ok := strings.CutPrefix(strings.TrimSpace(l), "skipped mods: "); ok {
			skipped, _ = strconv.Atoi(n)
		}
		if l == "stopped" {
			out, stopped = view.T("Stopped"), true
		} else if m := texDoneRe.FindStringSubmatch(l); m != nil {
			n, _ := strconv.Atoi(m[1])
			out = view.Tf("Converted %d textures to DDS · %s written", n, m[2])
		} else if m := texStoppedRe.FindStringSubmatch(l); m != nil {
			stopped = true
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			out = view.Tf("Stopped · %d textures converted · %d not", a, b)
		} else if m := texFailedRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			failed, _ = strconv.Atoi(m[1])
		}
	}
	if failed > 0 {
		out += view.Tf(", %d failed (they keep their PNG)", failed)
	}
	if skipped > 0 {
		out += view.Tf(", %d mods skipped", skipped)
	}
	return out, stopped
}

// TexturesStop asks the run to stop between files: what it converted stays.
func (s *API) TexturesStop() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.texStop == nil {
		return "", errors.New(view.T("Nothing is being converted"))
	}
	s.texStop()
	return view.T("Conversion stop requested"), nil
}

// TexturesClean deletes the DDS RimArcho wrote: scope "plan" or "all".
func (s *API) TexturesClean(scope, target string) (string, error) {
	return s.cleanTextures(scope, nil, target)
}

func (s *API) cleanTextures(scope string, refs []string, target string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy["textures"] {
		return "", errors.New(view.T("Textures are being converted. Wait for it to finish, or stop it"))
	}
	sc := app.TexPlan
	if scope == "all" {
		sc = app.TexAll
	}
	if len(refs) > 0 {
		sc = app.TexRefs
		refs = append([]string(nil), refs...)
	}
	obj := view.T("the current plan")
	if scope == "all" {
		obj = view.T("Every installed mod")
	}
	if len(refs) > 0 {
		obj = view.Tf("%d mods", len(refs))
	}
	sel, err := selectTextures(s.a, sc, target)
	if err != nil {
		return "", err
	}
	task := s.beginSelf(view.TaskTexClean, obj, nil)
	a, err := s.a.ReadSession()
	if err != nil {
		s.endSelf(task, err, "")
		return "", err
	}
	sel.pin(a)
	a.WorkspaceSnapshot()
	s.busy["textures"] = true
	s.texLast = TextureEvent{Text: view.TaskTitle(view.TaskTexClean)}
	go func() {
		defer a.Close()
		c, err := a.CleanTextures(refs, sc, false)
		s.mu.Lock()
		s.busy["textures"] = false
		s.mu.Unlock()
		s.invalidateInventory()
		text := ""
		if c != nil && (c.Left > 0 || err != nil) {
			text = view.Tf("DDS: %d deleted, %d changed and kept, %d failed", c.Files, c.Left, c.Failed)
			if err != nil {
				err = fmt.Errorf("%s: %w", text, err)
			}
		} else if err == nil {
			text = view.Tf("Deleted %d DDS RimArcho wrote (%s) · the game uses the PNGs again", c.Files, view.SizeText(c.Bytes))
		}
		s.endSelf(task, err, text)
	}()
	return view.T("Continues in the background"), nil
}

// TextureCaches is RimWorld 1.7's own texture cache in each data folder (10 §2).
func (s *API) TextureCaches() (*view.TextureCachePage, error) {
	return join(&s.flight, "TextureCaches", func() (*view.TextureCachePage, error) {
		a, err := s.detachedReader()
		if err != nil {
			return nil, err
		}
		defer a.Close()
		r, err := a.TextureCaches()
		if err != nil {
			return nil, err
		}
		return view.TextureCachePageOf(r), nil
	})
}

// TextureCachesClean moves to the recycle bin the caches of gone packs and Game Configs and the old cache
// versions; the page shows how much first.
func (s *API) TextureCachesClean() (string, error) {
	return s.cleanTextureCaches((*app.App).CleanTextureCaches, func(size string) string {
		return view.Tf("Moved %s of unused texture cache to the recycle bin", size)
	})
}

// TextureCachesCleanTests moves the test runs' caches to the recycle bin.
func (s *API) TextureCachesCleanTests() (string, error) {
	return s.cleanTextureCaches((*app.App).CleanTestTextureCaches, func(size string) string {
		return view.Tf("Moved %s of the test runs' texture cache to the recycle bin", size)
	})
}

func (s *API) cleanTextureCaches(clean func(*app.App, bool) (*app.TextureCacheReport, error), said func(string) string) (string, error) {
	a, err := s.a.ReadSession()
	if err != nil {
		return "", err
	}
	defer a.Close()
	r, err := clean(a, false)
	if r == nil {
		return "", err
	}
	return said(view.SizeText(r.Removed)), err
}
