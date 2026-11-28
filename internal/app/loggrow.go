package app

import (
	"bytes"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// A log the game is still writing (06 §5 "A growing log"): the game appends to Player.log
// and its companion log for the whole run, so each read would parse and attribute the whole
// file again. Instead the parser state of each such file is kept in the process, keyed by the
// file's identity, and a read parses only the bytes appended since the last one; attribution
// reuses each cluster whose inputs did not change (attrMemo). The result is the one a full
// analysis of the same bytes gives (TestGrowingLogEqualsFullAnalysis).

// growKeep is how long after its last write a log keeps its state: a log the game no longer
// writes is analysed once more and then read from the log cache.
const growKeep = 2 * time.Minute

// growMax bounds the files with kept state: the running game's Player.log and companion log,
// and one more (a just-ended run).
const growMax = 4

var growing = struct {
	sync.Mutex
	by map[string]*growFile
}{by: map[string]*growFile{}}

// growFile is the read state of one growing file.
type growFile struct {
	mu   sync.Mutex
	path string
	fi   os.FileInfo // identity: os.SameFile, and the creation time
	made time.Time
	off  int64  // bytes read
	sum  uint32 // CRC-32C of the first off bytes: a file rewritten from the start does not match
	used time.Time

	// Player.log: the section parser and the unterminated last line it has not been fed.
	p       *logs.Parser
	partial []byte
	memo    *attrMemo // attribution of its clusters (attribute)

	// companion log: the reader, which keeps its own unterminated line.
	c     *logs.Companion
	sawNL bool // the companion had a complete line (else a final read takes the whole file)
}

// growState returns the kept state of path, creating it when the file is being written
// (modified within growKeep) or always is true; nil for a file that is not growing. Its mu is
// held on return.
func growState(path string, fi os.FileInfo, always bool) *growFile {
	if !always && time.Since(fi.ModTime()) > growKeep {
		return nil
	}
	k := strings.ToLower(filepath.Clean(path))
	growing.Lock()
	g := growing.by[k]
	if g == nil {
		for key, o := range growing.by {
			// a state not read for a while belongs to a run that ended
			if time.Since(o.used) > growKeep {
				delete(growing.by, key)
			}
		}
		for len(growing.by) >= growMax {
			var oldest string
			for key, o := range growing.by {
				if oldest == "" || o.used.Before(growing.by[oldest].used) {
					oldest = key
				}
			}
			delete(growing.by, oldest)
		}
		g = &growFile{path: path}
		growing.by[k] = g
	}
	g.used = time.Now()
	growing.Unlock()
	g.mu.Lock()
	return g
}

// DropGrowingLogs forgets the kept state of every growing log (the game exited; the GUI calls it
// when the running game is gone).
func DropGrowingLogs() {
	growing.Lock()
	clear(growing.by)
	growing.Unlock()
}

// growingLogs is how many files have kept state, and how many clusters reads took from
// their attribution memos (tests).
func growingLogs() (files, hits int) {
	growing.Lock()
	defer growing.Unlock()
	for _, g := range growing.by {
		if g.memo != nil {
			hits += g.memo.hits
		}
	}
	return len(growing.by), hits
}

// errGrowReset: the file is not the one read so far (another run, truncated, rewritten).
var errGrowReset = errors.New("log replaced")

// advance reads the file from 0 to size, verifying that its first off bytes are the ones read
// before, and hands the new bytes to feed. It resets the state (and returns errGrowReset) when
// the file is another one, so the caller starts over.
func (g *growFile) advance(f *os.File, fi os.FileInfo, size int64, feed func([]byte)) error {
	made := logCreationTime(g.path, fi)
	if g.fi == nil || size < g.off || !os.SameFile(g.fi, fi) || !made.Equal(g.made) {
		g.reset(fi, made)
		if size == 0 {
			return nil
		}
	}
	h := crc32.New(castagnoli)
	buf := make([]byte, 256<<10)
	var pos int64
	for pos < size {
		n := int(min(int64(len(buf)), size-pos))
		m, err := f.ReadAt(buf[:n], pos)
		if m < n {
			if err == nil || errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			g.reset(fi, made)
			return err
		}
		b := buf[:n]
		if pos < g.off {
			// the prefix read before: only checked
			k := int(min(int64(n), g.off-pos))
			h.Write(b[:k])
			if pos+int64(k) == g.off && h.Sum32() != g.sum {
				g.reset(fi, made)
				return errGrowReset
			}
			b, pos = b[k:], pos+int64(k)
			if len(b) == 0 {
				continue
			}
		}
		h.Write(b)
		feed(b)
		pos += int64(len(b))
		g.off, g.sum = pos, h.Sum32()
	}
	return nil
}

func (g *growFile) reset(fi os.FileInfo, made time.Time) {
	// Windows reads a file's ID when SameFile first asks, from the path: read it now, while the
	// path is still this file.
	os.SameFile(fi, fi)
	// everything but the lock (held) and the attribution memo (checked per cluster)
	g.fi, g.made, g.off, g.sum = fi, made, 0, 0
	g.p, g.partial, g.c, g.sawNL = nil, nil, nil, false
}

// readLogGrowing is readLog for a log the game may still be writing: with kept state, it
// parses only what was appended. g is nil when the file is not growing or too large to read
// whole (06 §1); the caller then reads it in full. Otherwise g stays locked until the caller
// has used the File (release).
func readLogGrowing(path string, fi os.FileInfo, size int64) (lf *logs.File, mark logMark, g *growFile, err error) {
	if size > LogSizeLimit {
		return nil, logMark{}, nil, nil
	}
	if g = growState(path, fi, false); g == nil {
		return nil, logMark{}, nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		g.mu.Unlock()
		return nil, logMark{}, nil, err
	}
	defer f.Close()
	for try := 0; ; try++ {
		if g.p == nil {
			g.p, g.partial = logs.NewSectionParser(), nil
		}
		err = g.advance(f, fi, size, g.feedLines)
		if errors.Is(err, errGrowReset) && try == 0 {
			continue
		}
		break
	}
	if err != nil {
		g.mu.Unlock()
		return nil, logMark{}, nil, err
	}
	if g.p == nil {
		g.p = logs.NewSectionParser()
	}
	return g.p.Snapshot(g.partial), logMark{size, g.sum}, g, nil
}

// feedLines gives the parser the complete lines of b, keeping an unterminated end.
func (g *growFile) feedLines(b []byte) {
	if g.p == nil {
		g.p = logs.NewSectionParser()
	}
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			g.partial = append(g.partial, b...)
			return
		}
		if len(g.partial) > 0 {
			g.p.SectionLine(append(g.partial, b[:i+1]...))
			g.partial = g.partial[:0]
		} else {
			g.p.SectionLine(b[:i+1])
		}
		b = b[i+1:]
	}
}

// readCompanionGrowing is readCompanion(path, -1) for a companion log the game may still be
// writing; with paired, the companion of a growing Player.log, however long ago it was last
// written (a quiet run's Monitor log). release is nil when it is not growing (the caller reads
// it in full); otherwise the reader is shared with later reads and stays locked until release.
func readCompanionGrowing(path string, paired bool) (c *logs.Companion, mark logMark, release func()) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, logMark{}, nil
	}
	const limit = 256 << 20 // readCompanion's
	size := min(fi.Size(), limit)
	g := growState(path, fi, paired)
	if g == nil {
		return nil, logMark{}, nil
	}
	release = g.mu.Unlock
	f, err := os.Open(path)
	if err != nil {
		return nil, logMark{}, release
	}
	defer f.Close()
	feed := func(b []byte) {
		if g.c == nil {
			g.c = logs.NewCompanion(path)
		}
		g.sawNL = g.sawNL || bytes.IndexByte(b, '\n') >= 0
		g.c.Feed(b, false)
	}
	for try := 0; ; try++ {
		if g.c == nil {
			g.c, g.sawNL = logs.NewCompanion(path), false
		}
		err = g.advance(f, fi, size, feed)
		if errors.Is(err, errGrowReset) && try == 0 {
			continue
		}
		break
	}
	if err != nil {
		return nil, logMark{}, release
	}
	if !g.sawNL {
		// One unterminated line: a full read takes it as the whole file.
		c, m := readCompanion(path, size)
		return c, m, release
	}
	// A full read drops an unterminated last line after complete ones, as the reader does
	// while it waits for the rest.
	return g.c, logMark{size, g.sum}, release
}

// readLogAt reads a log as readLog does, through the kept state when the game is writing it;
// g (locked) is that state, nil after a full read.
func (a *App) readLogAt(path string, fi os.FileInfo) (*logs.File, logMark, *growFile, error) {
	if !a.fullLogReads {
		lf, mark, g, err := readLogGrowing(path, fi, fi.Size())
		if g != nil || err != nil {
			return lf, mark, g, err
		}
	}
	lf, mark, err := readLog(path, fi.Size())
	return lf, mark, nil, err
}
