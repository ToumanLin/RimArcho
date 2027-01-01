package analyze

import (
	"time"

	"github.com/ToumanLin/RimArcho/internal/xdoc"
)

// inactiveJob takes the disabled Mods' Def facts from the cache, or reads their files, on
// goroutines of its own while the Patch and Harmony layers run (05 §3 "Included
// Instances"). Only two things need those facts: a failed operation's reasons when no
// enabled Mod defines its target (target-inactive, unguarded; knowledge.definers) and the
// saved facts (log queries, missing-parent providers); Run waits for the rest when the
// Harmony layer ends. Everything it writes is its own until done is closed: its maps, and
// the ContentState of the Mods it reads.
type inactiveJob struct {
	done chan struct{}

	defs    map[string][]DefFact     // every disabled Mod's facts, cached or read
	newDefs map[string][]DefFact     // those read from their files (Output.NewDefs)
	patched map[string][]PatchTarget // their Patches XML targets (Output.PatchTargets)
	cached  int
	read    int // Mods read from their files

	lookups                         int
	cachedT, listT, filesT, elapsed time.Duration
	files                           *FileTimes
	waitedIn                        time.Duration // Run waited in a patch reason
	finished                        bool          // finishInactive merged it
	now                             func() time.Time
}

// startInactive starts the job for the inactive Mods. It parses on half the workers (at
// least one), as the simulation uses the others; its readers open files only within the
// Readers budget it shares with the Patch layer's (Input.opens), so it opens at full speed
// when the Patch layer opens nothing.
func (r *run) startInactive(inactive []*Mod) *inactiveJob {
	in := r.in
	j := &inactiveJob{done: make(chan struct{}), defs: map[string][]DefFact{}, newDefs: map[string][]DefFact{}, patched: map[string][]PatchTarget{}, now: in.now}
	go func() {
		defer close(j.done)
		start := in.now()
		laps := lapClock{now: in.now, last: start}
		var todo []*Mod
		var many map[string][]DefFact
		if in.CachedMany != nil && len(inactive) > 0 {
			keys := make(map[string]string, len(inactive))
			for _, m := range inactive {
				keys[m.Instance] = r.out.Content[m.Instance].FactKey()
			}
			many = in.CachedMany(keys)
		}
		for _, m := range inactive {
			if many != nil {
				j.lookups++
				if fs, ok := many[m.Instance]; ok {
					j.defs[m.Instance] = fs
					j.cached++
					continue
				}
			} else if in.Cached != nil {
				j.lookups++
				if fs, ok := in.Cached(m.Instance, r.out.Content[m.Instance].FactKey()); ok {
					j.defs[m.Instance] = fs
					j.cached++
					continue
				}
			}
			todo = append(todo, m)
		}
		laps.lap(&j.cachedT)
		defer func() { j.elapsed = in.now().Sub(start) }()
		if len(todo) == 0 {
			return
		}
		j.read = len(todo)
		jobs, paths, dirs := r.assetJobs(todo, "Defs")
		laps.lap(&j.listT)
		names := xdoc.NewNames() // the merged document's table is the simulation's
		ft := in.parseOrdered(paths, max(1, in.Workers/2), func(i int, evs []xdoc.Event, err error) {
			job := jobs[i]
			r.out.Content[job.mod.Instance].DefFiles++
			if err != nil {
				r.parseFailed(job, err, false)
				return
			}
			scratch := xdoc.New(names)
			sroot := scratch.NewElement("Defs")
			tops, lines := scratch.Build(sroot, evs, true, false)
			for k, t := range tops {
				j.defs[job.mod.Instance] = append(j.defs[job.mod.Instance], defFact(scratch, t, job.asset.Rel, int(lines[k])))
			}
		})
		ft.Dirs = dirs
		j.files = &ft
		pjobs, ppaths, _ := r.assetJobs(todo, "Patches")
		ops := map[string][]*Op{}
		in.parseOrdered(ppaths, max(1, in.Workers/2), func(i int, evs []xdoc.Event, err error) {
			if err == nil {
				inst := pjobs[i].mod.Instance
				ops[inst] = append(ops[inst], patchFileOps(names, evs)...)
			}
		})
		for inst, o := range ops {
			j.patched[inst] = patchTargets(o)
		}
		laps.lap(&j.filesT)
		for _, m := range todo {
			j.newDefs[m.Instance] = j.defs[m.Instance] // the key is recorded even with no defs
		}
	}()
	return j
}

// Tests: testInactiveFirst makes Run wait for the disabled Mods' job before the Patch
// layer; testWaiting, if set, is called when a wait for the job begins (it is not done).
var (
	testInactiveFirst bool
	testWaiting       func()
)

// wait blocks until the job is done and returns how long it blocked.
func (j *inactiveJob) wait() time.Duration {
	select {
	case <-j.done:
		return 0
	default:
	}
	t := j.now()
	if testWaiting != nil {
		testWaiting()
	}
	<-j.done
	return j.now().Sub(t)
}

// finishInactive waits for the disabled Mods' Def facts, adds them to the output (NewDefs,
// Stats.CachedMods, DefTimes) and lets the job's maps go: the cached Mods' facts are no
// longer needed, and a check keeps the output through its security scan and save. The wait
// is part of the Def phase (DefTimes.Waited, Stats.DefsMs).
func (r *run) finishInactive() {
	j, out := r.off, r.out
	if j == nil || j.finished {
		return
	}
	w := j.wait()
	j.finished = true
	for inst, fs := range j.newDefs {
		out.NewDefs[inst] = fs
	}
	for inst, ts := range j.patched {
		out.PatchTargets[inst] = ts
	}
	st := &out.Stats
	st.CachedMods += j.cached
	t := &st.DefTimes
	t.Lookups += j.lookups
	t.Cached, t.DisabledList, t.DisabledFiles, t.Inactive = j.cachedT, j.listT, j.filesT, j.elapsed
	t.Disabled = j.files
	t.Waited += w
	t.Total += w
	st.DefsMs = t.Total.Milliseconds()
	if j.read > 0 {
		r.in.progress("defs: %d inactive mods indexed (%d cached)", j.read, j.cached)
	}
	out.Findings = append(out.Findings, r.refFindings(j.defs)...)
	r.refs, r.code = nil, nil
	j.defs, j.newDefs, j.patched = nil, nil, nil
}
