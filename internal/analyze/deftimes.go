package analyze

import (
	"io"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/xdoc"
)

// DefTimes breaks the Def phase (Stats.DefsMs) down for the slow-check report (16 §2.14
// "Slow checks"); it changes nothing the analysis does. Three kinds of number, never added
// to each other:
//
//   - The steps Folders to Files, and Waited, are elapsed time, one after the other, and
//     cover Total but for small work between them. Cached to DisabledFiles are elapsed
//     too, beside the later layers (inactiveJob).
//   - FileTimes.Wait and Build are elapsed time inside the Files or DisabledFiles step.
//   - FileTimes.Open, Read and Parse are summed over the workers, which overlap each
//     other and the builder: together they can be several times the step.
//
// Go's clock can be coarse (on Windows up to about 16 ms a step) and includes the
// computer's sleep on Windows but not on Linux (17 §7.4).
type DefTimes struct {
	Total time.Duration

	Folders time.Duration // resolving every Mod's load folders, with its Def key
	DLLs    time.Duration // AssemblyKey: listing the enabled Mods' DLLs
	List    time.Duration // listing the enabled Mods' Def files
	Files   time.Duration // reading, parsing and building them
	// Waited: the run waited for the disabled Mods' facts, read beside the Patch and
	// Harmony layers (a patch reason needed them, or the Harmony layer ended first).
	// Part of Total; the steps below are not.
	Waited time.Duration

	// The disabled Mods' steps, one after the other on their own goroutines from the end
	// of the Def phase (Inactive is all of them): elapsed, never added to Total.
	Cached        time.Duration // the disabled Mods' Input.Cached calls
	DisabledList  time.Duration // listing the Def files of the disabled Mods not cached
	DisabledFiles time.Duration // reading, parsing and indexing them
	Inactive      time.Duration

	Lookups  int // Input.Cached calls; Stats.CachedMods of them found the Mod's facts
	Enabled  FileTimes
	Disabled *FileTimes // nil: no disabled Mod was read from its files

	// CPU is the process's CPU time during Total, all threads (nil: not known). Other work
	// in the same process counts too; a check's child has next to none.
	CPU *time.Duration
}

// FileTimes is what reading, parsing and building one set of files took (DefTimes says
// which numbers may be added).
type FileTimes struct {
	Dirs   int   // folders listed to find the files
	Files  int   // files read, the Failed ones too
	Packed int   // of Files, those from their Mod's pack: not opened
	Failed int   // files that could not be opened or read to their end
	Bytes  int64 // read

	Wait  time.Duration // elapsed: the builder waiting for the next file in order
	Build time.Duration // elapsed: the builder adding files (with its progress lines)

	Open  time.Duration // summed over the workers: opening
	Read  time.Duration // summed over the workers: reading to the end and closing
	Parse time.Duration // summed over the workers: parsing the XML

	// One file's opening and reading: the longest and its size, and how many took at
	// least SlowRead, and at least StalledRead (these count as slow too).
	Longest       time.Duration
	LongestBytes  int64
	Slow, Stalled int
}

// SlowRead and StalledRead: FileTimes.Slow and Stalled count reads of at least this long.
const (
	SlowRead    = 100 * time.Millisecond
	StalledRead = time.Second
)

// fileRead is one file's content, or why it could not be read, and what that took.
type fileRead struct {
	b          []byte
	err        error
	open, read time.Duration
	packed     bool // from its Mod's pack (Input.Files), not opened
}

func (t *FileTimes) add(f *fileRead) {
	d, n := f.open+f.read, int64(len(f.b))
	if t.Files == 0 || d > t.Longest {
		t.Longest, t.LongestBytes = d, n
	}
	t.Files++
	if f.packed {
		t.Packed++
	}
	if f.err != nil {
		t.Failed++
	}
	t.Bytes += n
	t.Open += f.open
	t.Read += f.read
	if d >= SlowRead {
		t.Slow++
	}
	if d >= StalledRead {
		t.Stalled++
	}
}

// merge adds what one worker measured.
func (t *FileTimes) merge(w *FileTimes) {
	if w.Files > 0 && (t.Files == 0 || w.Longest > t.Longest) {
		t.Longest, t.LongestBytes = w.Longest, w.LongestBytes
	}
	t.Files += w.Files
	t.Packed += w.Packed
	t.Failed += w.Failed
	t.Bytes += w.Bytes
	t.Open += w.Open
	t.Read += w.Read
	t.Parse += w.Parse
	t.Slow += w.Slow
	t.Stalled += w.Stalled
}

// timedRead is os.ReadFile (the same calls and buffer), with the opening timed apart from
// the rest.
func timedRead(path string, now func() time.Time) (r fileRead) {
	c := lapClock{now: now, last: now()}
	f, err := os.Open(path)
	c.lap(&r.open)
	if err != nil {
		r.err = err
		return r
	}
	r.b, r.err = readAll(f)
	f.Close()
	c.lap(&r.read)
	return r
}

func readAll(f *os.File) ([]byte, error) {
	const minBuf = 512
	var size int64
	if fi, err := f.Stat(); err == nil {
		size = fi.Size()
	}
	b := make([]byte, 0, max(size+1, minBuf)) // one byte for the final read at the end
	for {
		n, err := f.Read(b[len(b):cap(b)])
		b = b[:len(b)+n]
		if err == io.EOF {
			return b, nil
		}
		if err != nil {
			return b, err
		}
		if left := cap(b) - len(b); left == 0 || size == 0 && left < minBuf {
			b = slices.Grow(b, minBuf)
		}
	}
}

// lapClock times steps that follow each other: each ends where the next begins.
type lapClock struct {
	now  func() time.Time
	last time.Time
}

// lap adds the time since the last lap to d.
func (c *lapClock) lap(d *time.Duration) {
	t := c.now()
	*d += t.Sub(c.last)
	c.last = t
}

func (in *Input) cpu() (time.Duration, bool) {
	if in.CPU == nil {
		return 0, false
	}
	return in.CPU()
}

// endDefs closes the Def phase, which began at start with cpu0 of CPU time (if known).
func (r *run) endDefs(start time.Time, cpu0 time.Duration, known bool) {
	st := &r.out.Stats
	st.DefTimes.Total = r.in.now().Sub(start)
	st.DefsMs = st.DefTimes.Total.Milliseconds()
	if cpu, ok := r.in.cpu(); ok && known {
		cpu -= cpu0
		st.DefTimes.CPU = &cpu
	}
}

// parseOrdered reads files on in.Readers goroutines, tokenises them on workers goroutines
// and calls fn for each in order. Opening a file waits on the system (an antivirus scans it
// as it opens: 4–5 ms a file on some players' computers, 18 §2) and uses next to no CPU,
// so there are more readers than parsers. A reader opens only with a token of in.opens
// (when set), which every pipeline of a run shares. At most readers + 2×workers files are
// held in memory at once. Dirs is left to the caller.
func (in *Input) parseOrdered(paths []string, workers int, fn func(i int, evs []xdoc.Event, err error)) FileTimes {
	type res struct {
		evs []xdoc.Event
		err error
	}
	type read struct {
		i int
		f fileRead
	}
	readers := max(in.Readers, 1)
	// the builder's clock starts before any reader can move a test's clock
	var t FileTimes
	c := lapClock{now: in.now, last: in.now()}
	slots := make([]chan res, len(paths))
	for i := range slots {
		slots[i] = make(chan res, 1)
	}
	sem := make(chan struct{}, readers+workers*2)
	next := make(chan int)
	toParse := make(chan read, workers)
	var rg, pg sync.WaitGroup
	// each reader and worker writes its own part when it ends
	parts := make([]FileTimes, readers+workers)
	for w := range readers {
		rg.Add(1)
		go func() {
			defer rg.Done()
			var t FileTimes
			for i := range next {
				b, packed := in.packs.get(paths[i])
				f := fileRead{b: b, packed: packed}
				if !packed {
					if in.opens != nil {
						in.opens <- struct{}{}
					}
					f = in.read(paths[i], in.now)
					if in.opens != nil {
						<-in.opens
					}
					if f.err == nil {
						in.packs.keep(paths[i], f.b)
					}
				}
				t.add(&f)
				toParse <- read{i, f}
			}
			parts[w] = t
		}()
	}
	for w := range workers {
		pg.Add(1)
		go func() {
			defer pg.Done()
			var t FileTimes
			for r := range toParse {
				var evs []xdoc.Event
				err := r.f.err
				if err == nil {
					c := lapClock{now: in.now, last: in.now()}
					evs, err = xdoc.Parse(r.f.b)
					c.lap(&t.Parse)
				}
				slots[r.i] <- res{evs, err}
			}
			parts[readers+w] = t
		}()
	}
	go func() {
		for i := range paths {
			sem <- struct{}{}
			next <- i
		}
		close(next)
		rg.Wait()
		close(toParse)
	}()
	for i := range paths {
		r := <-slots[i]
		c.lap(&t.Wait)
		fn(i, r.evs, r.err)
		<-sem
		c.lap(&t.Build)
	}
	pg.Wait()
	for w := range parts {
		t.merge(&parts[w])
	}
	return t
}
