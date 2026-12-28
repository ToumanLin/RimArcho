package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/harmony"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// On-demand decompilation with ilspycmd (05 §5.4). Generated projects live in the
// managed Source library; identities and uses survive removed output.

// Decompiler turns dll into C# under outDir (a whole project, or one type when typ != "").
type Decompiler func(ctx context.Context, dll, outDir, typ string, refs []string) error

// ErrNoILSpy is returned when ilspycmd cannot be found.
var ErrNoILSpy = errors.New("ilspycmd not found. Install it with: dotnet tool install --global ilspycmd " +
	"(requires the .NET SDK; then reopen the terminal). RimArcho never installs it itself")

// ILSpyPath locates ilspycmd: ARCHO_ILSPYCMD, PATH, then ~/.dotnet/tools. ilspycmd 11 installs
// as a .cmd launcher; ilspyExe resolves it to the exe it starts.
func ILSpyPath() string {
	if p := os.Getenv("ARCHO_ILSPYCMD"); p != "" {
		return ilspyExe(p)
	}
	if p, err := exec.LookPath("ilspycmd"); err == nil {
		return ilspyExe(p)
	}
	if h, err := os.UserHomeDir(); err == nil {
		for _, n := range []string{"ilspycmd.exe", "ilspycmd.cmd", "ilspycmd"} {
			p := filepath.Join(h, ".dotnet", "tools", n)
			if _, err := os.Stat(p); err == nil {
				return ilspyExe(p)
			}
		}
	}
	return ""
}

var ilspyShimRe = regexp.MustCompile(`"%~dp0([^"]+)"`)

// ilspyExe returns the exe a dotnet-tool .cmd launcher starts ("%~dp0.store\…\ilspycmd.exe" %*),
// so arguments never pass through cmd.exe; any other path is returned as it is.
func ilspyExe(p string) string {
	if !strings.EqualFold(filepath.Ext(p), ".cmd") {
		return p
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return p
	}
	if m := ilspyShimRe.FindSubmatch(b); m != nil {
		exe := filepath.Join(filepath.Dir(p), string(m[1]))
		if _, err := os.Stat(exe); err == nil {
			return exe
		}
	}
	return p
}

// ErrTypeNotDecompiled: ilspycmd -t printed no type (the type is not in that assembly).
var ErrTypeNotDecompiled = errors.New("no such type in the assembly")

var (
	ilspyBannerRe = regexp.MustCompile(`(?m)^(?:You are not using the latest version of the tool, please update\.|Latest version is '[^']*' \(yours is '[^']*'\)|Could not find a type named '[^']*'\.)\r?$\n?`)
	typeDeclRe    = regexp.MustCompile(`\b(?:class|struct|interface|enum|record|delegate)\s+[\w<@]`)
)

// cleanILSpy drops what ilspycmd prints besides code (its update notice, "Could not find a type")
// and reports whether a type declaration remains.
func cleanILSpy(b []byte) ([]byte, bool) {
	b = bytes.TrimRight(ilspyBannerRe.ReplaceAll(b, nil), " \t\r\n")
	if len(b) > 0 {
		b = append(b, '\n')
	}
	return b, typeDeclRe.Match(b)
}

// ILSpyDecompiler runs ilspycmd.
func ILSpyDecompiler(ctx context.Context, dll, outDir, typ string, refs []string) error {
	exe := ILSpyPath()
	if exe == "" {
		return ErrNoILSpy
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	args := []string{dll}
	for _, r := range refs {
		args = append(args, "-r", r)
	}
	if typ != "" {
		args = append(args, "-t", typ)
		cmd := exec.CommandContext(ctx, exe, args...)
		hideWindow(cmd)
		var got bytes.Buffer
		cmd.Stdout = &got
		err := runTied(cmd)
		out := got.Bytes()
		if err != nil && len(out) == 0 {
			return fmt.Errorf("ilspycmd -t %s: %v", typ, err)
		}
		out, ok := cleanILSpy(out)
		if !ok {
			return fmt.Errorf("%w: %s", ErrTypeNotDecompiled, typ)
		}
		return os.WriteFile(filepath.Join(outDir, safeName(typ)+".cs"), out, 0o644)
	}
	args = append(args, "-p", "-o", outDir)
	cmd := exec.CommandContext(ctx, exe, args...)
	hideWindow(cmd)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := runTied(cmd); err != nil {
		return fmt.Errorf("ilspycmd: %v: %s", err, firstN(out.String(), 300))
	}
	return nil
}

// runTied runs a helper that ends with this process, however that ends: an AI client that
// kills archo mcp left ilspycmd decompiling for minutes.
func runTied(cmd *exec.Cmd) error {
	if err := startTied(cmd); err != nil {
		return err
	}
	return cmd.Wait()
}

// startTied starts cmd; when it returns, the helper is tied.
func startTied(cmd *exec.Cmd) error {
	tieChildBeforeStart(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	tieChild(cmd.Process.Pid)
	return nil
}

func firstN(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

var unsafeRe = regexp.MustCompile(`[^\w.+-]`)

func safeName(s string) string { return unsafeRe.ReplaceAllString(s, "_") }

// SourceDLL is one decompilable assembly of an instance.
type SourceDLL struct {
	Instance  string
	File      string // relative to the mod root
	Path      string
	Hash      string
	Dir       string // whole-project directory in the Source library
	Cached    bool
	PackageID string
	GameBuild string
	Kind      string
	Shared    []string // requested instances sharing this assembly, in scope order
}

func fileHash(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// SourceDLLs lists the effective, non-library assemblies of an instance.
func (a *App) SourceDLLs(st *LoadoutState, m *store.Mod) ([]*SourceDLL, error) {
	if err := a.Store.LoadDecls([]*store.Mod{m}); err != nil {
		return nil, err
	}
	active := map[string]bool{}
	for _, e := range st.List {
		if x := st.Ix.ByID[e.Instance]; x != nil {
			active[strings.TrimSuffix(strings.ToLower(x.PackageID), "_steam")] = true
		}
	}
	dir := st.Ix.ModDir(m)
	r := content.Resolve(dir, m.Decl().LoadFolders, st.GameMM(), func(p string) bool { return active[strings.TrimSuffix(strings.ToLower(p), "_steam")] })
	var out []*SourceDLL
	for _, as := range content.CodeFiles(dir, r.Folders) {
		if harmony.SkippedFor(filepath.Base(as.Path), m.PackageID, harmony.DefaultSkip) {
			continue
		}
		h, err := fileHash(as.Path)
		if err != nil {
			continue
		}
		d := &SourceDLL{Instance: m.ID, File: as.Rel, Path: as.Path, Hash: h, PackageID: m.PackageID, Kind: "mod"}
		if err := a.locateSource(d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// referenceDirs: the game's managed assemblies and every enabled mod's Assemblies folder
// that holds 0Harmony.dll, plus the DLL's own folder.
func (a *App) referenceDirs(st *LoadoutState, dll string) []string {
	var out []string
	if d := env.ManagedDir(st.Ix.Env.GameRoot); d != "" {
		out = append(out, d)
	}
	out = append(out, filepath.Dir(dll))
	harmonyDir := ""
	{
		for _, e := range st.List {
			m := st.Ix.ByID[e.Instance]
			if m == nil || !strings.Contains(strings.ToLower(m.PackageID), "harmony") {
				continue
			}
			filepath.WalkDir(st.Ix.ModDir(m), func(p string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.EqualFold(d.Name(), "0Harmony.dll") && harmonyDir == "" {
					harmonyDir = filepath.Dir(p)
				}
				return nil
			})
		}
	}
	if harmonyDir != "" {
		out = append(out, harmonyDir)
	}
	return out
}

func (a *App) decompiler() Decompiler {
	if a.Decompile != nil {
		return a.Decompile
	}
	return ILSpyDecompiler
}

// DecompileDLL publishes a whole project atomically and records reuse too.
func (a *App) DecompileDLL(ctx context.Context, st *LoadoutState, d *SourceDLL) error {
	release, err := a.sourceAccess(ctx, false, true)
	if err != nil {
		return err
	}
	defer release()
	unlock, err := a.lockSourceArtifact(ctx, d)
	if err != nil {
		return err
	}
	defer unlock()
	if err := a.claimSource(d); err != nil {
		return err
	}
	if d.Cached {
		return a.recordSourceUse(d, "project-hit", nil)
	}
	err = a.publishSource(ctx, st, d, "")
	return errors.Join(err, a.recordSourceUse(d, "project", err))
}

// DecompileType returns the source of one type, decompiling only that type unless the
// whole project is cached.
func (a *App) DecompileType(ctx context.Context, st *LoadoutState, ds []*SourceDLL, typ string) (string, string, error) {
	release, err := a.sourceAccess(ctx, false, true)
	if err != nil {
		return "", "", err
	}
	defer release()
	for _, d := range ds {
		if err := a.locateSource(d); err != nil {
			return "", "", err
		}
	}
	// 1. A cached project file named after the type.
	for _, d := range ds {
		if !d.Cached {
			continue
		}
		if p := findTypeFile(d.Dir, typ); p != "" {
			b, err := os.ReadFile(p)
			b, _ = cleanILSpy(b)
			return string(b), p, errors.Join(err, a.recordSourceUse(d, "type-hit", err))
		}
	}
	// 2. Decompile the type alone, from the DLL that defines it.
	owners, _ := a.Store.TypeOwners(typ)
	for _, d := range ds {
		match := d.Kind == "game" || len(owners) == 0
		for _, o := range owners {
			if o[0] == d.Instance && o[1] == d.File {
				match = true
			}
		}
		if !match {
			continue
		}
		src, p, err := a.sourceType(ctx, st, d, typ)
		if err != nil {
			if errors.Is(err, ErrNoILSpy) {
				return "", "", err
			}
			if ctx.Err() != nil {
				return "", "", ctx.Err()
			}
			continue
		}
		return src, p, nil
	}
	msg := fmt.Sprintf("type %s not found in %d assemblies", typ, len(ds))
	if c, _ := a.Store.TypesNamed(typ, 5); len(c) > 0 {
		msg += "; types with that name: " + strings.Join(c, ", ")
	}
	return "", "", errors.New(msg)
}

func findTypeFile(dir, typ string) string {
	name := typ
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}
	name = strings.ReplaceAll(name, "+", ".")
	var hit string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.EqualFold(d.Name(), name+".cs") && hit == "" {
			hit = p
		}
		return nil
	})
	return hit
}

// SourceHit is one search match.
type SourceHit struct {
	Instance string
	File     string // display path: <dll>/<path in project>
	Path     string // the decompiled file on disk
	Line     int
	Text     string
	Shared   []string
}

// SourceSearchResult is the outcome of SourceSearch.
type SourceSearchResult struct {
	Hits       []SourceHit
	Total      int
	Assemblies int
	Pending    int // not decompiled within the budget
	Errors     []string
	// Decompiled counts the assemblies this call decompiled, Took how long that phase
	// lasted, and Game says one of them was the game's own (a once-per-build run of
	// ilspycmd over the whole of Assembly-CSharp.dll, which the budget cannot cut short).
	Decompiled int
	Took       time.Duration
	Game       bool
	// Searched are the mods whose code was searched, the game aside: the command
	// reports what it left out (05 §5.4).
	Searched []string
}

// SourceSearch searches the library for the given instances, decompiling missing
// projects first. The budget stops new work; in-flight work finishes (0 = no limit).
func (a *App) SourceSearch(st *LoadoutState, mods []*store.Mod, pattern string, re *regexp.Regexp, limit int, budget time.Duration, progress func(string)) (*SourceSearchResult, error) {
	return a.SourceSearchContext(context.Background(), st, mods, pattern, re, limit, budget, progress)
}

// SourceSearchContext is SourceSearch that stops when ctx ends (the GUI's stop, a newer
// search): decompiling stops between assemblies and the search between files.
func (a *App) SourceSearchContext(ctx context.Context, st *LoadoutState, mods []*store.Mod, pattern string, re *regexp.Regexp, limit int, budget time.Duration, progress func(string), game ...bool) (*SourceSearchResult, error) {
	release, err := a.sourceAccess(ctx, false, true)
	if err != nil {
		return nil, err
	}
	defer release()
	res := &SourceSearchResult{}
	var uses []*SourceDLL
	for _, m := range mods {
		ds, err := a.SourceDLLs(st, m)
		if err != nil {
			return nil, err
		}
		res.Searched = append(res.Searched, m.ID)
		uses = append(uses, ds...)
	}
	if len(game) > 0 && game[0] {
		d, err := a.GameSourceDLL(st)
		if err != nil {
			return nil, err
		}
		uses = append(uses, d)
	}
	all, byHash := groupSourceDLLs(uses)
	res.Assemblies = len(all)
	var todo []*SourceDLL
	for _, d := range all {
		if !d.Cached {
			todo = append(todo, d)
		}
	}
	if len(todo) > 0 {
		if err := a.decompileForSearch(ctx, st, todo, budget, progress, res); err != nil {
			return nil, err
		}
	}
	for _, d := range uses {
		first := byHash[d.Hash+"|"+d.GameBuild]
		if first.Cached {
			d.Dir, d.Cached = first.Dir, true
			if err := a.recordSourceUse(d, "search-hit", nil); err != nil {
				return nil, err
			}
		}
	}
	m := newLineMatcher(pattern, re)
	for _, d := range all {
		if d.Cached {
			searchSourceDLL(ctx, d, m, limit, res)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(res.Hits, func(i, j int) bool { return st.Position(res.Hits[i].Instance) < st.Position(res.Hits[j].Instance) })
	return res, nil
}

// groupSourceDLLs groups before dispatch: identical assemblies (same hash and game build)
// share one job and one result. It returns the first of each, keyed in byHash, with the
// instances that share it.
func groupSourceDLLs(uses []*SourceDLL) (all []*SourceDLL, byHash map[string]*SourceDLL) {
	byHash = map[string]*SourceDLL{}
	for _, d := range uses {
		key := d.Hash + "|" + d.GameBuild
		if first := byHash[key]; first != nil {
			if !containsSourceInstance(first.Shared, d.Instance) {
				first.Shared = append(first.Shared, d.Instance)
			}
			continue
		}
		d.Shared = []string{d.Instance}
		byHash[key], all = d, append(all, d)
	}
	return all, byHash
}

// decompileForSearch decompiles the assemblies in todo with six workers until the budget
// runs out (0 = no limit); the rest are counted as pending.
func (a *App) decompileForSearch(ctx context.Context, st *LoadoutState, todo []*SourceDLL, budget time.Duration, progress func(string), res *SourceSearchResult) error {
	began := time.Now()
	deadline := time.Time{}
	if budget > 0 {
		deadline = time.Now().Add(budget)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	next := make(chan *SourceDLL)
	done := 0
	for w := 0; w < 6; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for d := range next {
				err := a.DecompileDLL(ctx, st, d)
				mu.Lock()
				done++
				if err != nil {
					res.Errors = append(res.Errors, fmt.Sprintf("%s %s: %v", st.Ix.Ref(d.Instance), d.File, err))
				} else {
					res.Decompiled++
					res.Game = res.Game || d.Kind == "game"
				}
				if progress != nil {
					progress(fmt.Sprintf("decompiled %d/%d assemblies", done, len(todo)))
				}
				mu.Unlock()
			}
		}()
	}
	var noILSpy bool
	var budgetC <-chan time.Time
	if !deadline.IsZero() {
		timer := time.NewTimer(time.Until(deadline))
		defer timer.Stop()
		budgetC = timer.C
	}
	for _, d := range todo {
		if ctx.Err() != nil || !deadline.IsZero() && time.Now().After(deadline) {
			res.Pending++
			continue
		}
		mu.Lock()
		noILSpy = len(res.Errors) > 0 && strings.Contains(res.Errors[0], "ilspycmd not found")
		mu.Unlock()
		if noILSpy {
			break
		}
		select {
		case next <- d:
		case <-ctx.Done():
			res.Pending++
		case <-budgetC:
			res.Pending++
		}
	}
	close(next)
	wg.Wait()
	res.Took = time.Since(began)
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, e := range res.Errors {
		if strings.Contains(e, "ilspycmd not found") {
			return ErrNoILSpy
		}
	}
	return nil
}

// searchSourceDLL searches one decompiled assembly's files and adds the hits, up to limit
// (0 = no limit). Files are read by several workers; the results are merged in file order,
// so the output does not depend on the schedule.
func searchSourceDLL(ctx context.Context, d *SourceDLL, m *lineMatcher, limit int, res *SourceSearchResult) {
	var files []string
	filepath.WalkDir(d.Dir, func(p string, de os.DirEntry, err error) error {
		if ctx.Err() != nil {
			return filepath.SkipAll
		}
		if err == nil && !de.IsDir() && strings.EqualFold(filepath.Ext(p), ".cs") {
			files = append(files, p)
		}
		return nil
	})
	found := make([]fileMatches, len(files))
	var next atomic.Int64
	var wg sync.WaitGroup
	for w := 0; w < min(searchWorkers, len(files)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= len(files) {
					return
				}
				found[i] = m.file(files[i], limit)
			}
		}()
	}
	wg.Wait()
	for i, f := range found {
		res.Total += f.total
		rel, _ := filepath.Rel(d.Dir, files[i])
		for _, h := range f.hits {
			if limit != 0 && len(res.Hits) >= limit {
				break
			}
			res.Hits = append(res.Hits, SourceHit{Instance: d.Instance, File: filepath.ToSlash(filepath.Join(filepath.Base(d.File), rel)), Path: files[i], Line: h.line, Text: h.text, Shared: d.Shared})
		}
	}
}
