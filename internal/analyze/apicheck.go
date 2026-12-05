package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/dotnet"
)

// Missing game API (05 §5.3 "Missing game API", dll.api-missing): each loaded DLL of an
// enabled Mod is bound the way Mono binds it, by name, against the game's Managed folder and
// the other enabled Mods' DLLs. A type no assembly defines throws TypeLoadException when the
// game reads the Mod's types; a member whose type no longer has it, with that signature,
// throws MissingMethodException or MissingFieldException when the method using it runs.
// References into assemblies that are not loaded at all (a soft dependency on a Mod that is
// not enabled) are left out: the Mod guards them, or the dependency check already says so.

// APICacheVersion is part of every key: it changes when the result of one DLL changes.
const APICacheVersion = 3

// APICache keeps one DLL's result between checks; nil computes every DLL.
type APICache interface {
	Get(key string) ([]byte, bool)
	Put(key string, b []byte)
}

// APIDLL is one effective DLL of an enabled Mod.
type APIDLL struct {
	Instance string
	Pkg      string
	File     string // relative to the Mod root
	Path     string
	Sum      string // SHA-256 of the file; "" computes it
	// NoCheck: a provider only, not checked itself (a harmony.DefaultSkip library: 0Harmony,
	// HugsLib or 0MultiplayerAPI copies, System.*, Newtonsoft …)
	NoCheck bool
	// Name is the assembly name (CheckAPI reads it; the file name when the DLL has none)
	Name string
}

// APIMissing is one reference that binds nowhere.
type APIMissing struct {
	// Kind: "type" (the type is not there), "member" (the type has no member of that name),
	// "signature" (it has one, with other parameters, return type or field type)
	Kind  string
	Ref   string   // Owner::Name(Types), or the type
	Scope string   // the assembly the reference names
	Area  string   // game (Assembly-CSharp*), unity, system, mod (another Mod's assembly), other
	From  string   // the Instance whose assembly it names ("" for the game)
	Users []string `json:",omitempty"` // methods using it, up to 3 (members only)
	// Newer: a later copy of the same assembly (another Mod's, by Instance) has it; the copy
	// From loads first, so the load order, not the Mod, is the cause
	Newer string `json:",omitempty"`
}

// APIResult is the check of one DLL.
type APIResult struct {
	Instance, Pkg, File string
	Refs                int
	Missing             []APIMissing
	// NoAssembly lists the referenced assemblies that nothing loads (soft dependencies).
	NoAssembly []string      `json:",omitempty"`
	Cached     bool          `json:"-"`
	Err        string        `json:",omitempty"`
	Dur        time.Duration `json:"-"`
}

// APIRuntime is how the game's runtime binds names: Mono binds exactly; the .NET runtime of
// RimWorld 1.7 (Waylith) redirects assembly names and binds members leniently, as its
// <game>.runtimeconfig.json says (ReadAPIRuntime).
type APIRuntime struct {
	// Redirects: assembly name patterns ("UnityEngine*") and the assembly they bind to, in
	// order; an empty target leaves the name as it is
	Redirects [][2]string
	// LaxSignatures: a method binds by name, instance or static, generic arity and parameter
	// count, a field by name (WaylithClr.LaxMemberSignatures)
	LaxSignatures bool
	// LaxTypes: a type its assembly does not define binds by name in the runtime's core
	// library (WaylithClr.LaxTypeRefResolution; seen with C# polyfill types)
	LaxTypes bool
	// Text is what the runtime was read from, for the cache key
	Text string
}

// ReadAPIRuntime reads the binding rules of the game in managed from its
// *.runtimeconfig.json (none for Mono builds: exact binding).
func ReadAPIRuntime(managed string) APIRuntime {
	var rt APIRuntime
	ms, _ := filepath.Glob(filepath.Join(managed, "*.runtimeconfig.json"))
	sort.Strings(ms)
	for _, p := range ms {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var cfg struct {
			RuntimeOptions struct {
				ConfigProperties map[string]any `json:"configProperties"`
			} `json:"runtimeOptions"`
		}
		if json.Unmarshal(b, &cfg) != nil {
			continue
		}
		props := cfg.RuntimeOptions.ConfigProperties
		if r, ok := props["WaylithClr.AssemblyNameRedirects"].(string); ok {
			for _, kv := range strings.Split(r, ";") {
				if k, v, ok := strings.Cut(kv, "="); ok && strings.TrimSpace(k) != "" {
					rt.Redirects = append(rt.Redirects, [2]string{strings.TrimSpace(k), strings.TrimSpace(v)})
				}
			}
		}
		if v, ok := props["WaylithClr.LaxMemberSignatures"].(bool); ok && v {
			rt.LaxSignatures = true
		}
		if v, ok := props["WaylithClr.LaxTypeRefResolution"].(bool); ok && v {
			rt.LaxTypes = true
		}
		sum := sha256.Sum256(b)
		rt.Text += filepath.Base(p) + ":" + hex.EncodeToString(sum[:8]) + ";"
	}
	return rt
}

// Redirect is the assembly name the runtime binds name to.
func (rt *APIRuntime) Redirect(name string) string { return rt.redirect(name) }

func (rt *APIRuntime) redirect(name string) string {
	for _, r := range rt.Redirects {
		p := r[0]
		var hit bool
		if strings.HasSuffix(p, "*") {
			hit = len(name) >= len(p)-1 && strings.EqualFold(name[:len(p)-1], p[:len(p)-1])
		} else {
			hit = strings.EqualFold(name, p)
		}
		if hit {
			if r[1] == "" {
				return name
			}
			return r[1]
		}
	}
	return name
}

// APIInput is what the check binds against.
type APIInput struct {
	Managed string // the game's Managed folder (env.ManagedDir)
	// Runtime: nil reads it from Managed (ReadAPIRuntime)
	Runtime *APIRuntime
	DLLs    []APIDLL // in load order; the first DLL of an assembly name is the one the game loads
	Cache   APICache
	Workers int
	// Trace, if set, hears how each reference of a DLL checked now was bound (diagnostics)
	Trace func(file string, ref dotnet.APIRef, how string)
}

// APIStats summarise a check.
type APIStats struct {
	DLLs, Checked, Cached, Flagged, Errors int
	Refs                                   int
	Ms                                     int64
}

// apiEntry is the cached result of a DLL: valid while every assembly it names binds to the
// same provider (Deps: lowercase name → provider sum, "g" game, "-" none).
type apiEntry struct {
	Deps   map[string]string
	Result APIResult
}

// apiWorld opens provider assemblies by name on demand.
type apiWorld struct {
	mu      sync.Mutex
	game    map[string]string // lowercase assembly (file) name → path
	gameFP  string
	mods    map[string]*APIDLL          // lowercase name → the DLL the game loads under it
	copies  map[string][]*APIDLL        // lowercase name → every Mod copy, in load order
	copyDep map[string]string           // lowercase name → dep of its copies
	other   map[string]*dotnet.Assembly // later copies opened, by path
	open    map[string]*dotnet.Assembly
	failed  map[string]bool
	types   map[string]*dotnet.APIType // name|type
	notType map[string]bool
	trace   func(file string, ref dotnet.APIRef, how string)
	rt      APIRuntime
}

func newAPIWorld(managed string, rt APIRuntime, all []*APIDLL) *apiWorld {
	w := &apiWorld{game: map[string]string{}, mods: map[string]*APIDLL{}, copies: map[string][]*APIDLL{}, other: map[string]*dotnet.Assembly{}, open: map[string]*dotnet.Assembly{},
		failed: map[string]bool{}, types: map[string]*dotnet.APIType{}, notType: map[string]bool{}, rt: rt}
	var fp []string
	if ents, err := os.ReadDir(managed); err == nil {
		for _, e := range ents {
			n := e.Name()
			if e.IsDir() || !strings.EqualFold(filepath.Ext(n), ".dll") {
				continue
			}
			w.game[strings.ToLower(strings.TrimSuffix(n, filepath.Ext(n)))] = filepath.Join(managed, n)
			if fi, err := e.Info(); err == nil {
				fp = append(fp, fmt.Sprintf("%s:%d:%d", strings.ToLower(n), fi.Size(), fi.ModTime().UnixNano()))
			}
		}
	}
	sort.Strings(fp)
	fp = append(fp, rt.Text)
	sum := sha256.Sum256([]byte(strings.Join(fp, "\n")))
	w.gameFP = hex.EncodeToString(sum[:12])
	for _, d := range all {
		n := strings.ToLower(rt.redirect(d.Name))
		if _, ok := w.game[n]; ok {
			continue // the game's own copy is loaded first
		}
		if w.mods[n] == nil {
			w.mods[n] = d
		}
		w.copies[n] = append(w.copies[n], d)
	}
	w.copyDep = map[string]string{}
	for n, cs := range w.copies {
		if len(cs) == 1 {
			w.copyDep[n] = cs[0].Sum
			continue
		}
		sums := make([]string, len(cs))
		for i, d := range cs {
			sums[i] = d.Sum
		}
		// the winner first; any copy's change counts (dll.api-order)
		h := sha256.Sum256([]byte(strings.Join(sums, ",")))
		w.copyDep[n] = "c" + hex.EncodeToString(h[:12])
	}
	return w
}

func asmName(file string) string {
	b := filepath.Base(file)
	return strings.ToLower(strings.TrimSuffix(b, filepath.Ext(b)))
}

// dep is what name binds to now, for cache validation.
func (w *apiWorld) dep(name string) string {
	n := strings.ToLower(w.rt.redirect(name))
	if _, ok := w.game[n]; ok {
		return "g"
	}
	if d, ok := w.copyDep[n]; ok {
		return d
	}
	return "-"
}

// assembly opens the assembly bound to name; nil when nothing loads one.
func (w *apiWorld) assembly(name string) *dotnet.Assembly {
	n := strings.ToLower(w.rt.redirect(name))
	if a := w.open[n]; a != nil || w.failed[n] {
		return a
	}
	p := w.game[n]
	if p == "" {
		if d := w.mods[n]; d != nil {
			p = d.Path
		}
	}
	if p == "" {
		w.failed[n] = true
		return nil
	}
	a, err := dotnet.Open(p)
	if err != nil {
		w.failed[n] = true
		return nil
	}
	w.open[n] = a
	return a
}

func (w *apiWorld) has(name string) bool {
	n := strings.ToLower(w.rt.redirect(name))
	_, g := w.game[n]
	return g || w.mods[n] != nil
}

// typeIn finds type name as bound from assembly scope, following forwarders; the assembly
// name it is defined in. ok false: scope is there and neither defines nor forwards it;
// known false: scope is not loaded.
func (w *apiWorld) typeIn(scope, name string, deps map[string]string) (t *dotnet.APIType, in string, known, ok bool) {
	return w.typeInLax(scope, name, w.rt.LaxTypes, deps)
}

// typeInLax records in deps (when not nil) what every assembly it visits binds to: the
// result is valid while they do not change.
func (w *apiWorld) typeInLax(scope, name string, lax bool, deps map[string]string) (t *dotnet.APIType, in string, known, ok bool) {
	for d := 0; d < 6; d++ {
		scope = w.rt.redirect(scope)
		if deps != nil {
			deps[strings.ToLower(scope)] = w.dep(scope)
		}
		a := w.assembly(scope)
		if a == nil {
			return nil, scope, d > 0, false
		}
		k := strings.ToLower(scope) + "|" + name
		if t := w.types[k]; t != nil {
			return t, scope, true, true
		}
		if !w.notType[k] {
			if t := a.APIType(name); t != nil {
				w.types[k] = t
				return t, scope, true, true
			}
			w.notType[k] = true
		}
		outer := name
		if i := strings.IndexByte(outer, '+'); i >= 0 {
			outer = outer[:i]
		}
		to := a.Forwards()[outer]
		if to == "" {
			if lax && d == 0 {
				for _, core := range []string{"System.Private.CoreLib", "mscorlib"} {
					if !strings.EqualFold(scope, core) && w.has(core) {
						if t, in, _, ok := w.typeInLax(core, name, false, deps); ok {
							return t, in, true, true
						}
					}
				}
			}
			return nil, scope, true, false
		}
		scope = to
	}
	return nil, scope, true, false
}

// member looks for key in t and its base types, as Mono does for a MemberRef. ok when found
// or when a base cannot be read (unknown is not missing); sameName: a member of that name
// was seen.
func (w *apiWorld) member(scope string, t *dotnet.APIType, kind byte, name, sig string, deps map[string]string) (ok, sameName bool, how string) {
	key := dotnet.APIKey(kind, name, sig)
	lax := ""
	if w.rt.LaxSignatures {
		lax = dotnet.APILaxKey(kind, name, sig)
	}
	loose := false
	for d := 0; t != nil && d < 24; d++ {
		if t.Members[key] {
			return true, true, "bound"
		}
		if lax != "" && t.Lax[lax] {
			return true, true, "bound by name and arity (lax runtime)"
		}
		if loose && t.Names[name] {
			return true, true, "bound by name in a generic base"
		}
		if t.Names[name] {
			sameName = true
		}
		if t.Base == "" {
			return false, sameName, ""
		}
		if t.BaseGeneric {
			loose = true
		}
		bs := scope
		if t.BaseScope != "" {
			bs = t.BaseScope
		}
		bt, in, _, found := w.typeIn(bs, t.Base, deps)
		if !found {
			// a root type outside the folders read (System.Object …) holds only its own few
			// members; any other base that cannot be read may hold anything
			if systemRoots[t.Base] {
				return objectMembers[name], sameName, "root " + t.Base
			}
			return true, sameName, "base not read: " + bs + " " + t.Base
		}
		t, scope = bt, in
	}
	return t == nil, sameName, "deep"
}

var systemRoots = map[string]bool{"System.Object": true, "System.ValueType": true, "System.Enum": true,
	"System.Delegate": true, "System.MulticastDelegate": true, "System.Attribute": true, "System.Exception": true}

var objectMembers = map[string]bool{"Equals": true, "GetHashCode": true, "ToString": true, "GetType": true,
	"MemberwiseClone": true, "Finalize": true, ".ctor": true}

// apiArea sorts an assembly name into the areas the finding reports on.
func apiArea(name string, mod bool) string {
	n := strings.ToLower(name)
	switch {
	case mod:
		return "mod"
	case strings.HasPrefix(n, "assembly-csharp"):
		return "game"
	case strings.HasPrefix(n, "unityengine") || strings.HasPrefix(n, "unity."):
		return "unity"
	case n == "mscorlib" || n == "netstandard" || n == "system" || strings.HasPrefix(n, "system.") || strings.HasPrefix(n, "mono.") || strings.HasPrefix(n, "microsoft."):
		return "system"
	}
	return "other"
}

// check binds one DLL's references; it returns what each assembly it visited bound to.
// The world is locked per reference, so that other DLLs' checks go on between them.
func (w *apiWorld) check(a *dotnet.Assembly, r *APIResult) map[string]string {
	trace := func(dotnet.APIRef, string) {}
	if w.trace != nil {
		trace = func(ref dotnet.APIRef, how string) { w.trace(r.File, ref, how) }
	}
	refs := a.APIRefs()
	r.Refs = len(refs)
	deps := map[string]string{}
	noAsm := map[string]bool{}
	rows := map[uint32]bool{}
	var memberRows []uint32 // MemberRef row of each member item, by its index in r.Missing
	for _, ref := range refs {
		m, row, how := w.bindLocked(ref, deps, noAsm)
		trace(ref, how)
		if m != nil {
			if row != 0 {
				rows[row] = true
			}
			r.Missing = append(r.Missing, *m)
			memberRows = append(memberRows, row)
		}
	}
	if len(rows) > 0 {
		by := a.RefUsers(0x0A, rows, 3)
		for i, row := range memberRows {
			if row != 0 {
				r.Missing[i].Users = by[row]
			}
		}
	}
	for n := range noAsm {
		r.NoAssembly = append(r.NoAssembly, n)
	}
	sort.Strings(r.NoAssembly)
	sort.Slice(r.Missing, func(i, j int) bool { return r.Missing[i].Ref < r.Missing[j].Ref })
	return deps
}

func (w *apiWorld) bindLocked(ref dotnet.APIRef, deps map[string]string, noAsm map[string]bool) (*APIMissing, uint32, string) {
	w.mu.Lock()
	defer w.mu.Unlock() // also when a malformed DLL panics (checkOne recovers)
	return w.bind(ref, deps, noAsm)
}

// bind binds one reference (w.mu held): the item when it binds nowhere, with its MemberRef
// row for a member, and how it went (Trace).
func (w *apiWorld) bind(ref dotnet.APIRef, deps map[string]string, noAsm map[string]bool) (*APIMissing, uint32, string) {
	scope := ref.Scope
	deps[strings.ToLower(w.rt.redirect(scope))] = w.dep(scope)
	if !w.has(scope) {
		noAsm[scope] = true
		return nil, 0, "no assembly"
	}
	t, in, known, ok := w.typeIn(scope, ref.Owner, deps)
	if !ok && !known {
		noAsm[in] = true // forwarded to an assembly nothing loads
		return nil, 0, "forwarded to no assembly: " + in
	}
	mod := w.mods[strings.ToLower(in)]
	m := &APIMissing{Ref: ref.Text, Scope: in, Area: apiArea(in, mod != nil)}
	if mod != nil {
		m.From = mod.Instance
	}
	if !ok {
		// a member of a missing type is said by the type's own TypeRef
		if ref.Kind != 'T' {
			return nil, 0, "missing type in " + in
		}
		m.Kind, m.Ref = "type", ref.Owner
		m.Newer = w.laterCopyHas(in, ref, deps)
		return m, 0, "missing type in " + in
	}
	if ref.Kind == 'T' {
		return nil, 0, "bound"
	}
	if ref.Sig == "?" {
		return nil, 0, "signature not decoded"
	}
	found, same, how := w.member(in, t, ref.Kind, ref.Name, ref.Sig, deps)
	if found {
		return nil, 0, how
	}
	m.Kind = "member"
	if same {
		m.Kind = "signature"
	}
	m.Newer = w.laterCopyHas(in, ref, deps)
	return m, ref.Row, "missing member in " + in + " " + how
}

// laterCopyHas names the Mod whose later copy of assembly name has what ref needs, when the
// copy that loads first does not (w.mu held): the load order is the cause (dll.api-order).
func (w *apiWorld) laterCopyHas(name string, ref dotnet.APIRef, deps map[string]string) string {
	cs := w.copies[strings.ToLower(name)]
	for _, c := range cs[min(1, len(cs)):] {
		a := w.other[c.Path]
		if a == nil {
			x, err := dotnet.Open(c.Path)
			if err != nil {
				continue
			}
			w.other[c.Path], a = x, x
		}
		t := a.APIType(ref.Owner)
		if t == nil {
			continue
		}
		if ref.Kind == 'T' {
			return c.Instance
		}
		if ok, _, _ := w.member(name, t, ref.Kind, ref.Name, ref.Sig, deps); ok {
			return c.Instance
		}
	}
	return ""
}

// readAPISum reads a DLL whose sum the caller did not give (tests count the reads).
var readAPISum = os.ReadFile

// apiKey names a DLL's cached result for this game build.
func apiKey(sum, gameFP string) string {
	return sum + "-g" + gameFP + "-v" + strconv.Itoa(APICacheVersion)
}

// CheckAPI binds the references of every DLL the game loads (05 §5.3 "Missing game API").
// Results are in input order, one per checked DLL; skipped DLLs and later copies of a name
// have none.
func CheckAPI(in APIInput) ([]*APIResult, APIStats) {
	t0 := time.Now()
	var st APIStats
	workers := in.Workers
	if workers <= 0 {
		workers = 4
	}
	// sums first: the cache and the providers need them
	ds := make([]*APIDLL, len(in.DLLs))
	var wg sync.WaitGroup
	next := make(chan int)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				d := in.DLLs[i]
				if d.Sum == "" {
					if b, err := readAPISum(d.Path); err == nil {
						s := sha256.Sum256(b)
						d.Sum = hex.EncodeToString(s[:])
					}
				}
				if d.Name == "" {
					d.Name = apiAssemblyName(d, in.Cache)
				}
				ds[i] = &d
			}
		}()
	}
	for i := range in.DLLs {
		next <- i
	}
	close(next)
	wg.Wait()
	seen := map[string]bool{}
	var loaded []*APIDLL
	for _, d := range ds {
		n := strings.ToLower(d.Name)
		if seen[n] {
			continue // a later copy of a name: the game keeps the first
		}
		seen[n] = true
		loaded = append(loaded, d)
	}
	st.DLLs = len(loaded)
	rt := in.Runtime
	if rt == nil {
		r := ReadAPIRuntime(in.Managed)
		rt = &r
	}
	w := newAPIWorld(in.Managed, *rt, ds)
	w.trace = in.Trace
	var todo []*APIDLL
	for _, d := range loaded {
		if d.NoCheck {
			continue
		}
		// a DLL whose name the runtime binds to another assembly is replaced by it
		// (0PrepatcherAPI → RimWorldWaylith.PrepatcherCompat in 1.7)
		n := strings.ToLower(d.Name)
		if !strings.EqualFold(rt.redirect(n), n) {
			continue
		}
		if _, ok := w.game[n]; ok {
			continue // the game's own assembly of that name is the one loaded
		}
		todo = append(todo, d)
	}
	out := make([]*APIResult, len(todo))
	next = make(chan int)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				out[i] = w.checkOne(todo[i], in.Cache)
			}
		}()
	}
	for i := range todo {
		next <- i
	}
	close(next)
	wg.Wait()
	for _, r := range out {
		st.Checked++
		st.Refs += r.Refs
		if r.Cached {
			st.Cached++
		}
		if r.Err != "" {
			st.Errors++
		}
		if len(r.Missing) > 0 {
			st.Flagged++
		}
	}
	st.Ms = time.Since(t0).Milliseconds()
	return out, st
}

// apiAssemblyName is the assembly name of a DLL, as the game matches copies: from the cache
// by content, else read; the file name when it has none (not a .NET assembly).
func apiAssemblyName(d APIDLL, cache APICache) string {
	key := "name-" + d.Sum
	if cache != nil && d.Sum != "" {
		if b, ok := cache.Get(key); ok && len(b) > 0 {
			return string(b)
		}
	}
	n := ""
	if a, err := dotnet.Open(d.Path); err == nil {
		n = a.AssemblyName()
	}
	if n == "" {
		return asmName(d.File)
	}
	if cache != nil && d.Sum != "" {
		cache.Put(key, []byte(n))
	}
	return n
}

func (w *apiWorld) checkOne(d *APIDLL, cache APICache) (r *APIResult) {
	t0 := time.Now()
	defer func() {
		// a malformed DLL must not end the check (05 §5.3): it is an error of that DLL
		if p := recover(); p != nil {
			r = &APIResult{Instance: d.Instance, Pkg: d.Pkg, File: d.File, Err: fmt.Sprint("cannot read: ", p), Dur: time.Since(t0)}
		}
	}()
	key := apiKey(d.Sum, w.gameFP)
	if cache != nil && d.Sum != "" {
		if b, ok := cache.Get(key); ok {
			var e apiEntry
			if json.Unmarshal(b, &e) == nil {
				valid := true
				w.mu.Lock()
				for n, s := range e.Deps {
					if w.dep(n) != s {
						valid = false
						break
					}
				}
				w.mu.Unlock()
				if valid {
					r := e.Result
					r.Instance, r.Pkg, r.File, r.Cached = d.Instance, d.Pkg, d.File, true
					r.Dur = time.Since(t0)
					return &r
				}
			}
		}
	}
	r = &APIResult{Instance: d.Instance, Pkg: d.Pkg, File: d.File}
	a, err := dotnet.Open(d.Path)
	if err != nil {
		r.Err = err.Error()
		r.Dur = time.Since(t0)
		return r
	}
	deps := w.check(a, r)
	r.Dur = time.Since(t0)
	if cache != nil && d.Sum != "" {
		e := apiEntry{Deps: deps, Result: *r}
		e.Result.Instance, e.Result.Pkg, e.Result.File = "", "", ""
		if b, err := json.Marshal(e); err == nil {
			cache.Put(key, b)
		}
	}
	return r
}
