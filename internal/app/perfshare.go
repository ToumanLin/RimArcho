package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Performance reports that leave this computer or come from another (19 §10.1).

// PerfFileExt ends the name of an exported report another RimArcho can open.
const PerfFileExt = ".archoperf.json"

// perfFileMax is the largest report file read: one of 100 runs of a 1,000-Mod list is under
// a quarter of it.
const perfFileMax = 16 << 20

// What a report file may hold at most; RimArcho itself never writes as much.
const (
	perfMaxRuns   = perfMaxTimes * perfMaxSaves
	perfMaxList   = 10_000
	perfMaxPart   = 2_000 // entries of any other list
	perfMaxString = 4_000 // bytes of one text, cut beyond
	perfMaxNumber = 1e15
)

// ErrPerfFile: a file is no performance report this RimArcho can open.
var ErrPerfFile = errors.New("not a performance report RimArcho can open")

// decodePerf reads a report strictly: a known version, no unknown field, nothing behind it,
// sizes and numbers in range. Its texts are cleaned of control and direction characters.
func decodePerf(b []byte) (*PerfReport, error) {
	var head struct {
		Format int `json:"rimarcho_perf_report"`
	}
	if len(b) > perfFileMax {
		return nil, fmt.Errorf("%w: it is larger than %d MB", ErrPerfFile, perfFileMax>>20)
	}
	if err := json.Unmarshal(b, &head); err != nil || head.Format == 0 {
		return nil, ErrPerfFile
	}
	if head.Format != PerfFormat {
		return nil, fmt.Errorf("%w: it is of version %d, and this RimArcho reads version %d: update RimArcho", ErrPerfFile, head.Format, PerfFormat)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	r := &PerfReport{}
	if err := d.Decode(r); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPerfFile, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("%w: something follows the report", ErrPerfFile)
	}
	if err := checkPerf(r); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPerfFile, err)
	}
	mapStrings(reflect.ValueOf(r).Elem(), cleanPerfText)
	return r, nil
}

func checkPerf(r *PerfReport) error {
	n := len(r.Sides)
	switch {
	case r.Kind == PerfSingle && n == 1, r.Kind == PerfCompare && n == 2, r.Kind == PerfGrowth && n >= 2 && n <= perfMaxSaves:
	default:
		return fmt.Errorf("a %q report with %d sides", cleanPerfText(r.Kind), n)
	}
	if len(r.Runs) == 0 || len(r.Runs) > perfMaxRuns || r.Times < 0 || r.Times > perfMaxTimes {
		return fmt.Errorf("%d runs", len(r.Runs))
	}
	if !perfTimeOK(r.At) {
		return errors.New("its time is out of range")
	}
	for i := range r.Sides {
		if s := &r.Sides[i]; len(s.Mods) > perfMaxList || !perfTimeOK(s.SavedAt) {
			return fmt.Errorf("side %d is out of range", i+1)
		}
	}
	for i, run := range r.Runs {
		if run.Side < 0 || run.Side >= n || !perfTimeOK(run.At) || (run.Perf == nil) == (run.Error == "") {
			return fmt.Errorf("run %d is out of range", i+1)
		}
	}
	return checkRange(reflect.ValueOf(r).Elem(), "")
}

func perfTimeOK(t time.Time) bool { return t.IsZero() || t.Year() >= 1970 && t.Year() < 2200 }

// checkRange refuses a huge number and a list too long, anywhere in v; a negative number,
// which no figure here can be, becomes 0.
func checkRange(v reflect.Value, field string) error {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			return checkRange(v.Elem(), field)
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			return nil
		}
		for i := range v.NumField() {
			if err := checkRange(v.Field(i), v.Type().Field(i).Name); err != nil {
				return err
			}
		}
	case reflect.Slice:
		if v.Len() > perfMaxPart && field != "Mods" {
			return fmt.Errorf("%s has %d entries", field, v.Len())
		}
		if v.Len() > perfMaxList {
			return fmt.Errorf("%s has %d entries", field, v.Len())
		}
		for i := range v.Len() {
			if err := checkRange(v.Index(i), field); err != nil {
				return err
			}
		}
	case reflect.Float64:
		if v.Float() > perfMaxNumber {
			return fmt.Errorf("%s is out of range", field)
		}
		v.SetFloat(max(0, v.Float()))
	case reflect.Int, reflect.Int64:
		if float64(v.Int()) > perfMaxNumber {
			return fmt.Errorf("%s is out of range", field)
		}
		v.SetInt(max(0, v.Int()))
	}
	return nil
}

// mapStrings puts every text in v through f.
func mapStrings(v reflect.Value, f func(string) string) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			mapStrings(v.Elem(), f)
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			return
		}
		for i := range v.NumField() {
			mapStrings(v.Field(i), f)
		}
	case reflect.Slice:
		for i := range v.Len() {
			mapStrings(v.Index(i), f)
		}
	case reflect.String:
		v.SetString(f(v.String()))
	}
}

// cleanPerfText drops what could disturb a terminal or turn a line around (control, format
// and direction characters), puts a text on one line and cuts a huge one.
func cleanPerfText(s string) string {
	if len(s) > perfMaxString {
		s = s[:perfMaxString]
		for len(s) > 0 && !utf8.ValidString(s[max(0, len(s)-utf8.UTFMax):]) {
			s = s[:len(s)-1]
		}
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t' || r == '\r' || r == '\u2028' || r == '\u2029':
			return ' '
		case unicode.IsControl(r), r == utf8.RuneError, unicode.Is(unicode.Cf, r) && r != '\u200d' && r != '\u200c': // joiners: emoji, Persian
			return -1
		}
		return r
	}, s)
}

// OpenPerf reads a report file another RimArcho exported and keeps it in the list, marked as
// opened. The same file opened again is the same report.
func (a *App) OpenPerf(file string) (*PerfReport, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, perfFileMax+1))
	if err != nil {
		return nil, err
	}
	r, err := decodePerf(b)
	if err != nil {
		return nil, err
	}
	// what only this computer decides, whatever the file says
	r.ID, r.Pinned, r.Opened = "", false, true
	if name, err := perfName(r.Name); err != nil {
		r.Name = string([]rune(r.Name)[:perfNameMax])
	} else {
		r.Name = name
	}
	for i := range r.Sides {
		r.Sides[i].EnvID = ""
	}
	for i := range r.Runs {
		r.Runs[i].RunName = ""
	}
	for _, s := range a.PerfReports() {
		if s.Opened && s.At.Equal(r.At) && s.Done == r.OK() && s.Kind == r.Kind {
			if old, err := a.readPerf(s.ID); err == nil && samePerf(old, r) {
				return old, nil
			}
		}
	}
	return r, a.keepPerf(r)
}

// samePerf: two reports hold the same runs of the same sides.
func samePerf(x, y *PerfReport) bool {
	bx, _ := json.Marshal([]any{x.Sides, x.Runs})
	by, _ := json.Marshal([]any{y.Sides, y.Runs})
	return bytes.Equal(bx, by)
}

// SharedPerf is r as it may leave this computer: without ids and folder names of this
// RimArcho, and with every text free of the Windows user name, file paths and the Steam
// account. A save is only named, never held.
func (a *App) SharedPerf(r *PerfReport) *PerfReport {
	b, _ := json.Marshal(r) // a copy of its own
	c := &PerfReport{}
	_ = json.Unmarshal(b, c)
	c.ID, c.Pinned, c.Opened = "", false, false
	for i := range c.Sides {
		c.Sides[i].EnvID = ""
	}
	for i := range c.Runs {
		c.Runs[i].RunName = ""
	}
	clean := a.perfRedactor()
	mapStrings(reflect.ValueOf(c).Elem(), func(s string) string { return cleanPerfText(clean(s)) })
	return c
}

// PerfClean is the cleaning SharedPerf gives a report's texts, for a Mod name taken from this
// computer's list.
func (a *App) PerfClean() func(string) string {
	clean := a.perfRedactor()
	return func(s string) string { return cleanPerfText(clean(s)) }
}

// PerfData is r as the data file another RimArcho opens.
func (a *App) PerfData(r *PerfReport) ([]byte, error) {
	b, err := json.MarshalIndent(a.SharedPerf(r), "", " ")
	return append(b, '\n'), err
}

// WritePerfExport writes an exported report where the player said.
func (a *App) WritePerfExport(file string, b []byte) error { return writeFileAtomic(file, b) }

// PerfFileName is a file name for r's export with extension ext.
func (a *App) PerfFileName(r *PerfReport, ext string) string {
	name := strings.Map(func(c rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, c) || unicode.IsControl(c) {
			return '_'
		}
		return c
	}, a.SharedPerf(r).Title())
	if c := []rune(name); len(c) > 60 {
		name = string(c[:60])
	}
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "report"
	}
	return "RimArcho " + name + " " + r.At.In(a.Loc).Format("2006-01-02") + ext
}

var (
	// a drive path: folders may hold spaces, the last part ends at one
	drivePathRe = regexp.MustCompile(`(?i)(?:\\\\\?\\|file:///?)?\b[a-z]:[\\/]+(?:[^\\/:*?"<>|\r\n]+[\\/]+)*[^\\/:*?"<>|\r\n\s,;)\]']*`)
	// a network path
	netPathRe = regexp.MustCompile(`\\\\[^\\/:*?"<>|\r\n\s]+\\(?:[^\\/:*?"<>|\r\n]+[\\/]+)*[^\\/:*?"<>|\r\n\s,;)\]']*`)
	// a Linux or macOS path: under a root where a user's files can be folders may hold spaces
	rootPathRe = regexp.MustCompile(`(?:file://)?/(?:home|Users|root|mnt|media|run|tmp|var|opt|private|Volumes|usr|data)/(?:[^/:*?"<>|\r\n]+/)*[^/:*?"<>|\r\n\s,;)\]']*`)
)

// perfCommonNames are user names too ordinary to give anyone away, which as words would
// punch holes in Mod names and messages.
var perfCommonNames = map[string]bool{"admin": true, "administrator": true, "user": true, "users": true, "owner": true, "pc": true, "home": true,
	"game": true, "gamer": true, "player": true, "steam": true, "core": true, "default": true, "public": true, "test": true, "root": true,
	"mod": true, "mods": true, "rimworld": true, "windows": true, "guest": true}

// localUser names the home folder and the user of this computer; tests replace it.
var localUser = func() (home string, names []string) {
	home, _ = os.UserHomeDir()
	names = append(names, filepath.Base(home), os.Getenv("USERNAME"))
	if u, err := user.Current(); err == nil {
		name := u.Username
		if i := strings.LastIndex(name, `\`); i >= 0 { // DOMAIN\name
			name = name[i+1:]
		}
		names = append(names, name, u.Name)
	}
	return home, names
}

// perfRedactor takes file paths (but for the file's own name), the user's name and the Steam
// account out of a text.
func (a *App) perfRedactor() func(string) string {
	home, users := localUser()
	type word struct {
		re   *regexp.Regexp
		to   string
		long bool
	}
	var words []word
	add := func(v, to string) {
		v = strings.TrimSpace(v)
		if utf8.RuneCountInString(v) < 2 || perfCommonNames[strings.ToLower(v)] || v == "." || v == string(filepath.Separator) {
			return
		}
		words = append(words, word{regexp.MustCompile(`(?i)` + regexp.QuoteMeta(v)), to, utf8.RuneCountInString(v) >= 5})
	}
	for _, u := range users {
		add(u, "<user>")
	}
	if a.Store != nil {
		for _, v := range a.agentRedactValues() {
			add(v.Value, v.Placeholder)
		}
	}
	last := func(p string) string { // of a path of any system: a text may come from another
		return path.Base(strings.ReplaceAll(strings.TrimRight(p, `\/`), `\`, "/"))
	}
	base := func(p string) string {
		b := last(p)
		if b == "." || b == "/" || strings.HasSuffix(b, ":") || home != "" && strings.EqualFold(b, last(home)) {
			return "<path>"
		}
		return "<path>/" + b
	}
	return func(s string) string {
		if s == "" {
			return s
		}
		for _, re := range []*regexp.Regexp{drivePathRe, netPathRe, rootPathRe} {
			s = re.ReplaceAllStringFunc(s, base)
		}
		for _, w := range words {
			if w.long { // no other word holds it by chance
				s = w.re.ReplaceAllLiteralString(s, w.to)
			} else {
				s = replaceWord(w.re, s, w.to)
			}
		}
		return s
	}
}

// replaceWord replaces matches of re that are no part of a longer Latin word or number.
func replaceWord(re *regexp.Regexp, s, to string) string {
	edge := func(r rune) bool { return r > unicode.MaxLatin1 || !unicode.IsLetter(r) && !unicode.IsDigit(r) }
	var b strings.Builder
	at := 0
	for _, m := range re.FindAllStringIndex(s, -1) {
		before, _ := utf8.DecodeLastRuneInString(s[:m[0]])
		after, _ := utf8.DecodeRuneInString(s[m[1]:])
		first, _ := utf8.DecodeRuneInString(s[m[0]:])
		last, _ := utf8.DecodeLastRuneInString(s[:m[1]])
		if m[0] > 0 && !edge(before) && !edge(first) || m[1] < len(s) && !edge(after) && !edge(last) {
			continue
		}
		b.WriteString(s[at:m[0]])
		b.WriteString(to)
		at = m[1]
	}
	return b.String() + s[at:]
}
