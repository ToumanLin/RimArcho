//go:build windows || cgo

package gui

import (
	"context"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

type buildPageJob struct {
	tex  int
	keep bool // every game version's folders kept (BuildOptions.KeepVersions)
	page *view.BuildPage
	err  error
	done bool
}

type buildPageReader struct {
	mu      sync.Mutex
	seq     uint64
	job     *buildPageJob
	workers sync.WaitGroup
}

// BuildPage starts a private reader and returns its ticket before measuring folders
// (16 §2.6, 16 §3.1). Only the latest request may publish a result. A request for the same
// textures while that measurement is on its way joins it with a new ticket instead of
// measuring the folders again (16 §8.9). keep copies every Mod whole, with its folders for
// other game versions (10 §2).
func (s *API) BuildPage(tex int, keep bool) (uint64, error) {
	b := &s.buildRead
	b.mu.Lock()
	if b.job != nil && !b.job.done && b.job.tex == tex && b.job.keep == keep {
		b.seq++
		id := b.seq
		b.mu.Unlock()
		return id, nil
	}
	b.mu.Unlock()
	r, err := s.detachedReader()
	if err != nil {
		return 0, err
	}
	b.mu.Lock()
	b.seq++
	id := b.seq
	job := &buildPageJob{tex: tex, keep: keep}
	b.job = job
	b.workers.Add(1)
	b.mu.Unlock()
	go func() {
		defer b.workers.Done()
		defer r.Close()
		defer s.free.soon()
		p, err := measureBuildPage(r, tex, keep)
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.job == job {
			job.page, job.err, job.done = p, err, true
		}
	}()
	return id, nil
}

// BuildPageResult returns nil while measuring; superseded tickets are invalid (16 §3.1).
func (s *API) BuildPageResult(id uint64) (*view.BuildPage, error) {
	b := &s.buildRead
	b.mu.Lock()
	defer b.mu.Unlock()
	if id != b.seq || b.job == nil {
		return nil, context.Canceled
	}
	if !b.job.done {
		return nil, nil
	}
	return b.job.page, b.job.err
}

func measureBuildPage(r *app.App, tex int, keep bool) (*view.BuildPage, error) {
	st, err := r.Loadout()
	if err != nil {
		return nil, err
	}
	plan, chip := st.Plan.Name, view.EnvChip(st.Ix.Env.Name, st.Ix.Env.GameVersion)
	name := view.DefaultPackName(r, plan)
	pl, err := r.PlanPack(name, keep)
	if err == nil {
		view.PlanTextures(r, pl, tex)
	}
	dir := r.PacksDir()
	if err != nil {
		return nil, err
	}
	pl.Measure(dir)
	p := view.BuildPageOf(pl, plan, chip, dir, tex)
	p.Name = name
	if t := r.TextureTool(); t != nil && t.Err == "" {
		p.ToolOK = true
	}
	return p, nil
}
