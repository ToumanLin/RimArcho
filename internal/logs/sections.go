package logs

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
)

const trimPrefix = "[RimArcho] Trimmed log middle: "
const trimSuffix = " bytes omitted"

// TrimMarker is the single line that replaces the middle of a trimmed log.
func TrimMarker(omitted int64) string {
	return fmt.Sprintf("%s%d%s\n", trimPrefix, omitted, trimSuffix)
}

// ParseSections reads a file's retained sections. After a gap, offsets in the
// returned File count analysed lines and the phase is unknown until a marker.
func ParseSections(head io.Reader, tail io.Reader, omitted int64) (*File, error) {
	p := NewParser()
	p.compact = make(map[entrySampleKey]entrySamples)
	p.F.OmittedBytes = omitted
	if err := p.readSection(head, false); err != nil {
		return nil, err
	}
	if tail != nil {
		p.Gap()
		if err := p.readSection(tail, true); err != nil {
			return nil, err
		}
	}
	resolveRefs(p.F)
	return p.F, nil
}

// Gap ends the current entry and forgets state that the omitted middle may have changed.
func (p *Parser) Gap() {
	p.Close()
	p.phase, p.afterSubnode, p.hugsHeader = UnknownPhase, false, false
}

// Continuation identifies lines belonging to an earlier Unity log entry.
func Continuation(line string) bool { return isContinuation(line) }

func (p *Parser) readSection(r io.Reader, tail bool) error {
	b := bufio.NewReaderSize(r, 4096)
	p.secTail = tail
	for {
		line, err := b.ReadSlice('\n')
		if len(line) > 0 {
			p.SectionLine(line)
		}
		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = b.ReadSlice('\n')
		}
		if err != nil {
			p.Close()
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// sectionMaxLine is how much of a line a section reads; the rest of a longer line is skipped.
const sectionMaxLine = 4096

// SectionLine feeds one line of a retained section as ParseSections reads it: raw is the line
// with its newline (the last line of a file may lack it); only its first 4 KiB count. A trim
// marker ends the current entry, and a section that starts inside a stack skips the stack's
// remaining lines. The live analysis of a growing log feeds its new lines here (06 §6).
func (p *Parser) SectionLine(raw []byte) {
	text := strings.TrimRight(string(raw[:min(len(raw), sectionMaxLine)]), "\r\n")
	if value, ok := strings.CutPrefix(text, trimPrefix); ok {
		number, _ := strings.CutSuffix(value, trimSuffix)
		if n, parseErr := strconv.ParseInt(number, 10, 64); parseErr == nil && n > 0 && number != value {
			p.Gap()
			p.F.Trimmed = true
			p.F.OmittedBytes += n
			p.F.Lines++
			p.secTail = true
			return
		}
	}
	// The section can begin inside a stack, after the initial partial line.
	if p.secTail && Continuation(text) {
		p.F.Lines++
		return
	}
	p.Line(text)
	p.secTail = false
}

// NewSectionParser starts a parser that reads a log's first section as ParseSections does,
// line by line (SectionLine); Snapshot gives the File read so far.
func NewSectionParser() *Parser {
	p := NewParser()
	p.compact = make(map[entrySampleKey]entrySamples)
	return p
}

// Snapshot is the File ParseSections returns for the lines fed so far followed by partial, an
// unterminated last line ("" for none), as if the file ended there. The parser itself is
// unchanged and goes on with later lines: the entry still open, the samples and the File are
// copied where the end of the file would change them, and the rest is shared.
func (p *Parser) Snapshot(partial []byte) *File {
	q := p.fork()
	if len(partial) > 0 {
		q.SectionLine(partial)
	}
	q.Close()
	// resolveRefs, without changing the parser's own entries
	orig := map[string]*Entry{}
	for _, e := range q.F.Entries {
		if e.Ref != "" && !e.Dup && len(e.Frames) > 0 {
			orig[e.Ref] = e
		}
	}
	for i, e := range q.F.Entries {
		if e.Dup && len(e.Frames) == 0 {
			if o := orig[e.Ref]; o != nil {
				c := *e
				c.Frames = o.Frames
				q.F.Entries[i] = &c
			}
		}
	}
	return q.F
}

// fork is a parser that can read on from p's state without changing p: what the fork changes
// is its own (File, entry list, open entry, Ref originals), and a sample p kept is copied
// before the fork counts another repeat into it.
func (p *Parser) fork() *Parser {
	q := *p
	f := *p.F
	f.Entries = slices.Clone(p.F.Entries)
	f.Phases = slices.Clip(p.F.Phases)
	f.GameMarks = slices.Clip(p.F.GameMarks)
	q.F = &f
	q.orig = maps.Clone(p.orig)
	q.xinner = slices.Clip(p.xinner)
	if p.cur != nil {
		c := *p.cur
		c.Extra = slices.Clip(c.Extra)
		c.Frames = slices.Clone(c.Frames)
		for i := range c.Frames {
			c.Frames[i].Harmony = slices.Clip(c.Frames[i].Harmony)
		}
		q.cur = &c
	}
	if p.compact != nil {
		q.compact = map[entrySampleKey]entrySamples{}
		q.base = p
	}
	return &q
}

type entrySampleKey struct {
	phase *Phase
	text  string
}

type entrySamples struct {
	last *Entry
	kept int
	idx  int // last's place in F.Entries
	own  bool
}

func (p *Parser) addEntry(e *Entry) {
	if p.compact == nil {
		p.F.Entries = append(p.F.Entries, e)
	}
}

func (p *Parser) keepSample(e *Entry) {
	var b strings.Builder
	add := func(s string) {
		b.WriteString(strconv.Itoa(len(s)))
		b.WriteByte(':')
		b.WriteString(s)
	}
	add(e.Message)
	add(e.Level)
	add(e.Ref)
	if e.Dup {
		b.WriteByte('d')
	}
	for _, x := range e.Extra {
		b.WriteByte('x')
		add(x)
	}
	for _, fr := range e.Frames {
		b.WriteByte('f')
		add(fr.Text)
		if fr.Caller {
			b.WriteByte('c')
		}
		for _, patch := range fr.Harmony {
			b.WriteByte('p')
			add(patch.Text)
		}
	}
	key := entrySampleKey{e.Phase, b.String()}
	sample, ok := p.compact[key]
	if !ok && p.base != nil {
		// a fork reads its parser's samples; the first change copies the entry (fork)
		sample = p.base.compact[key]
	}
	if sample.kept == 5 {
		if p.base != nil && !sample.own {
			c := *sample.last
			sample.last, sample.own = &c, true
			p.F.Entries[sample.idx] = &c
			p.compact[key] = sample
		}
		sample.last.count++
		return
	}
	p.F.Entries = append(p.F.Entries, e)
	p.compact[key] = entrySamples{last: e, kept: sample.kept + 1, idx: len(p.F.Entries) - 1, own: p.base != nil}
}
