package modsec

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"math/bits"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/zeebo/xxh3"

	"github.com/ToumanLin/RimArcho/internal/dotnet"
)

// MaxDLL is the largest DLL the scan reads; a larger one leaves the Mod's analysis incomplete.
const MaxDLL = 64 << 20

// DLL is what one DLL can do (05 §5.7). It depends only on the file's bytes, so it is cached
// by SHA-256 (cache.go) and shared by every Mod and version that ships the same file.
type DLL struct {
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	Managed bool   `json:"managed,omitempty"` // a .NET assembly (else native code, or not a PE file)
	Name    string `json:"name,omitempty"`    // the assembly name
	Library string `json:"library,omitempty"` // a well-known library by SHA-256: not rated
	// Bits: everything some method of the DLL does itself
	Bits Bit `json:"bits,omitempty"`
	// ByName: bits found only as names passed to reflection ("System.Net.WebClient")
	ByName Bit `json:"by_name,omitempty"`
	// Roots: the distinct sets of bits one method reaches through the DLL's own calls, with the
	// method that reaches each set with the least code, and how (05 §5.7 "Call graph")
	Roots []Root `json:"roots,omitempty"`
	// Startup: what the methods the game runs at start reach (a Verse.Mod constructor, the static
	// constructor of a [StaticConstructorOnStartup] type), within reachDepth
	Startup Bit `json:"startup,omitempty"`
	// Letters: for each letter or dialog whose buttons open a page or start a program, what
	// its buttons reach and the strings of the method that builds it
	Letters []Root `json:"letters,omitempty"`
	// Embedded: DLLs carried inside this one as resources, scanned too
	Embedded []string `json:"embedded,omitempty"`
	// Evidence: for each bit, up to evidenceKept "Type.Method: what" lines
	Evidence map[string][]string `json:"evidence,omitempty"`
	Signs    []string            `json:"signs,omitempty"`      // obfuscation signs
	Strings  []string            `json:"strings,omitempty"`    // notable strings (URLs, invites), at most stringsKept
	Methods  int                 `json:"methods,omitempty"`    // methods with a body
	MinHash  []uint32            `json:"minhash,omitempty"`    // of the method names, for copy detection
	Incomp   string              `json:"incomplete,omitempty"` // why the analysis is incomplete
	Err      string              `json:"error,omitempty"`
}

// Root is one set of bits reached from one method.
type Root struct {
	// Untrusted: the root reaches a web address that is not on a trusted host (trustedHost)
	Untrusted bool     `json:"untrusted,omitempty"`
	Bits      Bit      `json:"bits"`
	Method    string   `json:"method"`
	Via       []string `json:"via,omitempty"` // per bit: "Type.Method: what" (the method that has it)
}

const (
	evidenceKept = 4
	stringsKept  = 20
	rootsKept    = 64
	minHashSize  = 64
	bfsLimit     = 20000
)

// interesting bits: a reach set made of these only is not kept as a root
const quiet = Reflect | Base64 | SURL | SLure | Emit | Native | OpenFolder | Restart | WriteFile

// ScanDLL reads the DLL at path. A file that is not .NET, too large or unreadable comes back
// with Managed false and Incomp or Err set; the error is only for a file that cannot be read.
func ScanDLL(path string) (*DLL, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return scanBytes(path, b), nil
}

// scanBytes is ScanDLL with the file already read.
func scanBytes(path string, b []byte) *DLL { return scanDepth(context.Background(), b, 0) }

// scanDepth scans b; depth counts DLLs embedded in DLLs (only one level is read). nil when
// ctx ended before it was done.
func scanDepth(ctx context.Context, b []byte, depth int) *DLL {
	sum := sha256.Sum256(b)
	d := &DLL{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(b))}
	if lib := knownLibrary(d.SHA256); lib != "" {
		d.Library, d.Managed = lib, true
		return d
	}
	if len(b) > MaxDLL {
		d.Incomp = fmt.Sprintf("larger than %d MB: not read", MaxDLL>>20)
		return d
	}
	if len(b) < 2 || b[0] != 'M' || b[1] != 'Z' {
		d.Incomp = "not a program file"
		return d
	}
	a, err := dotnet.OpenBytes(b)
	if err != nil {
		if strings.Contains(err.Error(), "not a .NET") {
			d.Incomp = "native code: not read"
			d.Bits |= Native
		} else {
			d.Incomp = "unreadable: " + err.Error()
		}
		return d
	}
	d.Managed = true
	d.Name = a.Identity().Name
	s := &dllScan{ctx: ctx, a: a, d: d, ev: map[Bit][]string{}, depth: depth}
	s.run()
	if ctx.Err() != nil {
		return nil // cut short
	}
	return d
}

// maxEmbedded is the largest DLL read from inside another one.
const maxEmbedded = 32 << 20

// method is what the scan keeps of one MethodDef.
type method struct {
	urls    []string // its web addresses (at most 4)
	bits    Bit
	callees []uint32
	ev      map[Bit]string // the first evidence of each bit
	label   string
}

type dllScan struct {
	ctx     context.Context
	a       *dotnet.Assembly
	d       *DLL
	ms      []method // by row-1
	ev      map[Bit][]string
	strs    map[string]bool
	reflect bool
	byName  []byName
	// special: state machines and the Mod's own windows and letters, by TypeDef row
	special map[uint32]int
	depth   int
	reach   []Bit
	// letters: methods that show a letter or dialog, and the methods their buttons run
	letters map[uint32][]uint32
}

type byName struct {
	row uint32
	bit Bit
	s   string
}

func (s *dllScan) run() {
	a := s.a
	n := a.MethodCount()
	s.ms = make([]method, n)
	s.strs = map[string]bool{}
	s.special = s.specialTypes()
	s.letters = map[uint32][]uint32{}
	for row := uint32(1); row <= uint32(n); row++ {
		if row%256 == 0 && s.ctx.Err() != nil {
			return
		}
		s.method(row)
	}
	s.pinvokes()
	// Names handed to reflection count only when the DLL uses reflection at all.
	if s.reflect {
		for _, x := range s.byName {
			m := &s.ms[x.row-1]
			if add := x.bit &^ m.bits; add != 0 {
				m.bits |= add
				s.d.ByName |= add
				s.note(m, x.row, add, fmt.Sprintf("string %q used by name", clip(x.s, 60)))
			}
		}
	}
	for i := range s.ms {
		s.d.Bits |= s.ms[i].bits
	}
	s.d.Evidence = map[string][]string{}
	for b, l := range s.ev {
		s.d.Evidence[bitKey(b)] = l
	}
	s.signs()
	s.roots()
	s.minHash()
	for str := range s.strs {
		s.d.Strings = append(s.d.Strings, str)
	}
	sort.Strings(s.d.Strings)
	if len(s.d.Strings) > stringsKept {
		s.d.Strings = s.d.Strings[:stringsKept]
	}
}

// bitKey names a bit in the stored evidence map.
func bitKey(b Bit) string { return fmt.Sprintf("%d", bits.TrailingZeros64(uint64(b))) }

// Kinds of special types.
const (
	stateMachine = 1 // an iterator or async method's state machine: MoveNext runs without a visible call
	drawnType    = 2 // the Mod's own window or letter: the game calls its overrides
)

// specialTypes marks the types whose methods run without a visible call. Creating a window or
// letter, or referring to a state machine, reaches all its methods. Closure classes are not
// special: each lambda is reached by the ldftn that makes its delegate.
func (s *dllScan) specialTypes() map[uint32]int {
	a := s.a
	out := map[uint32]int{}
	var drawn func(row uint32, depth int) bool
	drawn = func(row uint32, depth int) bool {
		if depth > 8 {
			return false
		}
		base := a.BaseType(row)
		switch {
		case base == "":
			return false
		case base == "Verse.Window" || base == "Verse.Letter" || base == "Verse.ChoiceLetter" || base == "Verse.LetterWithTimeout" ||
			base == "Verse.StandardLetter" || base == "RimWorld.ChoiceLetter" || strings.HasPrefix(base, "Verse.Dialog_") || strings.HasPrefix(base, "RimWorld.Dialog_"):
			return true
		}
		if r := a.TypeRow(base); r != 0 && r != row {
			return drawn(r, depth+1)
		}
		return false
	}
	for row := uint32(1); row <= uint32(a.TypeCount()); row++ {
		name := a.TypeName(row)
		switch {
		case strings.Contains(name, ">d__"):
			out[row] = stateMachine
		case drawn(row, 0):
			out[row] = drawnType
		}
	}
	return out
}

func (s *dllScan) note(m *method, row uint32, b Bit, what string) {
	if m.ev == nil {
		m.ev = map[Bit]string{}
	}
	if m.label == "" {
		m.label = s.a.MethodLabel(row)
	}
	line := m.label + ": " + what
	if _, ok := m.ev[b]; !ok {
		m.ev[b] = line
	}
	if l := s.ev[b]; len(l) < evidenceKept {
		s.ev[b] = append(l, line)
	}
}

// method reads one body: the APIs it calls, its strings and its calls to the DLL's own code.
func (s *dllScan) method(row uint32) {
	a := s.a
	m := &s.ms[row-1]
	body := a.Body(row)
	if body == nil {
		return
	}
	s.d.Methods++
	ins := dotnet.DecodeIL(body)
	strs := s.strings(ins)
	ctx, actions := s.context(row, ins, strs)
	s.calls(m, row, ins, ctx)
	if m.bits&Letter != 0 && len(actions) > 0 {
		s.letters[row] = actions
	}
	n := 0
	for i, in := range ins {
		if in.Op == 0x72 {
			s.str(m, row, strs[n], s.compared(ins, i))
			n++
		}
	}
	s.startupFolder(m, row, ins)
}

// strings are the string constants a body loads.
func (s *dllScan) strings(ins []dotnet.Instr) []string {
	var strs []string
	for _, in := range ins {
		if in.Op == 0x72 {
			strs = append(strs, s.a.UserString(uint32(in.Arg)))
		}
	}
	return strs
}

// compared: the string constant at i is only compared with another string (name ==
// "WriteProcessMemory", name.Equals("…", comparison)): the call that takes it is String's own.
func (s *dllScan) compared(ins []dotnet.Instr, i int) bool {
	i++
	if i < len(ins) {
		if _, ok := constInt(ins[i]); ok { // a StringComparison
			i++
		}
	}
	if i >= len(ins) || ins[i].Op != 0x28 && ins[i].Op != 0x6f {
		return false
	}
	mem, ok := s.a.Member(uint32(ins[i].Arg))
	if !ok || mem.Owner != "System.String" {
		return false
	}
	switch mem.Name {
	case "op_Equality", "op_Inequality", "Equals", "StartsWith", "EndsWith", "Contains", "IndexOf":
		return true
	}
	return false
}

// context reads what a body's other instructions say about its Process.Start calls, and the
// methods its delegates point to (a letter's or dialog's buttons).
func (s *dllScan) context(row uint32, ins []dotnet.Instr, strs []string) (methodCtx, []uint32) {
	a := s.a
	ctx := methodCtx{}
	for _, str := range strs {
		if strings.HasPrefix(strings.ToLower(str), "http") {
			ctx.url = true
		}
	}
	name := strings.ToLower(a.MethodName(row) + " " + a.MethodDeclType(row))
	ctx.folder = strings.Contains(name, "folder") || strings.Contains(name, "directory") || strings.Contains(name, "explorer")
	var actions []uint32
	for _, in := range ins {
		if in.Op != 0x28 && in.Op != 0x6f && in.Op != 0xfe06 && in.Op != 0xfe07 {
			continue
		}
		mem, ok := a.Member(uint32(in.Arg))
		if !ok {
			continue
		}
		if in.Op == 0xfe06 || in.Op == 0xfe07 {
			if mem.Def != 0 {
				actions = append(actions, mem.Def)
			}
			continue
		}
		ctx.note(mem)
	}
	return ctx, actions
}

// note records what one call says about the method's Process.Start calls.
func (ctx *methodCtx) note(mem dotnet.Member) {
	switch {
	case mem.Owner == "UnityEngine.Application" && mem.Name == "OpenURL":
		ctx.openURL = true
	case strings.HasPrefix(mem.Owner, "System.IO.Directory") || mem.Owner == "System.IO.Path" && mem.Name == "GetDirectoryName" ||
		mem.Owner == "Verse.GenFilePaths":
		ctx.folder = true
	case mem.Owner == "System.Diagnostics.Process" && mem.Name == "GetCurrentProcess" || mem.Owner == "System.Environment" && mem.Name == "GetCommandLineArgs" ||
		mem.Owner == "Verse.GenCommandLine" || mem.Owner == "System.Diagnostics.ProcessModule" && mem.Name == "get_FileName":
		ctx.self = true
	}
}

// calls records a body's calls: edges to the DLL's own methods, and the capabilities of the
// calls to code outside it.
func (s *dllScan) calls(m *method, row uint32, ins []dotnet.Instr, ctx methodCtx) {
	a := s.a
	seen := map[uint32]bool{}
	edge := func(to uint32) {
		if to != 0 && to != row && !seen[to] {
			seen[to] = true
			m.callees = append(m.callees, to)
		}
	}
	all := func(t uint32) {
		for _, x := range a.Methods(t) {
			edge(x.Row)
		}
	}
	var named, used string // Dynamic: a type found by a computed name, then called, created or set
	for i, in := range ins {
		switch in.Op {
		case 0x28, 0x6f, 0x73, 0xfe06, 0xfe07: // call, callvirt, newobj, ldftn, ldvirtftn
		case 0x29: // calli: a call through a function pointer (C# delegate* unmanaged)
			s.set(m, row, CallPtr, "calli (a call through a function pointer)")
			continue
		case 0x7b, 0x7c, 0x7d: // a struct state machine is started by setting its fields
			if mem, ok := a.Member(uint32(in.Arg)); ok {
				if t := a.TypeRow(mem.Owner); t != 0 && s.special[t] == stateMachine {
					all(t)
				}
			}
			continue
		case 0x7e, 0x7f: // ldsfld, ldsflda: the static constructor that filled the field
			if mem, ok := a.Member(uint32(in.Arg)); ok {
				if t := a.TypeRow(mem.Owner); t != 0 {
					for _, x := range a.Methods(t) {
						if x.Name == ".cctor" {
							edge(x.Row)
						}
					}
				}
			}
			continue
		default:
			continue
		}
		mem, ok := a.Member(uint32(in.Arg))
		if !ok {
			continue
		}
		edge(mem.Def)
		t := a.TypeRow(mem.Owner)
		if t != 0 && (s.special[t] == stateMachine || s.special[t] == drawnType && in.Op == 0x73) {
			all(t)
		}
		if mem.Def != 0 && mem.Owner != "" && t != 0 {
			continue // the DLL's own method: its own body says what it does
		}
		switch {
		case typeByName(mem) && !literalName(mem, ins, i):
			named = mem.Owner + "." + mem.Name
		case dynamicUse(mem):
			used = mem.Owner + "." + mem.Name
		}
		s.api(m, row, mem, ins, i, ctx)
	}
	if named != "" && used != "" {
		s.set(m, row, Dynamic, named+" with a computed name, then "+used)
	}
}

// typeByName: a call that finds a type by its name.
func typeByName(mem dotnet.Member) bool {
	return mem.Name == "GetType" && (mem.Owner == "System.Type" || mem.Owner == "System.Reflection.Assembly" || mem.Owner == "System.Reflection.Module") && mem.Params > 0
}

// dynamicUse: a call that runs, creates or sets what reflection found.
func dynamicUse(mem dotnet.Member) bool {
	switch mem.Owner {
	case "System.Reflection.MethodBase", "System.Reflection.MethodInfo", "System.Reflection.ConstructorInfo":
		return mem.Name == "Invoke"
	case "System.Activator":
		return mem.Name == "CreateInstance"
	case "System.Reflection.PropertyInfo", "System.Reflection.FieldInfo":
		return mem.Name == "SetValue"
	case "System.Type":
		return mem.Name == "InvokeMember"
	case "System.Delegate":
		return mem.Name == "DynamicInvoke"
	}
	return false
}

// pinvokes gives each [DllImport] method the bits of its entry point; its callers reach it.
func (s *dllScan) pinvokes() {
	for _, p := range s.a.PInvokes() {
		if p.Method == 0 || int(p.Method) > len(s.ms) {
			continue
		}
		m := &s.ms[p.Method-1]
		what := p.Module + "!" + p.Name
		b := Native
		for _, r := range nativeRules {
			if strings.HasPrefix(strings.ToLower(p.Name), strings.ToLower(r.name)) {
				b |= r.bit
			}
		}
		for x := b; x != 0; x &= x - 1 {
			s.set(m, p.Method, x&-x, what)
		}
	}
}

// startupFolder: Environment.GetFolderPath(SpecialFolder.Startup / CommonStartup).
func (s *dllScan) startupFolder(m *method, row uint32, ins []dotnet.Instr) {
	for i, in := range ins {
		if in.Op != 0x28 || i == 0 {
			continue
		}
		if mem, ok := s.a.Member(uint32(in.Arg)); ok && mem.Owner == "System.Environment" && mem.Name == "GetFolderPath" {
			if v, ok := constInt(ins[i-1]); ok && (v == 7 || v == 24) {
				s.set(m, row, SAutostart, "the Startup folder (Environment.GetFolderPath)")
			}
		}
	}
}

func (s *dllScan) set(m *method, row uint32, b Bit, what string) {
	m.bits |= b
	s.note(m, row, b, what)
}

// api classifies one call to code outside the DLL.
// methodCtx is what a method's other instructions say about its Process.Start calls.
type methodCtx struct {
	url, openURL, folder, self bool
}

func (s *dllScan) api(m *method, row uint32, mem dotnet.Member, ins []dotnet.Instr, i int, ctx methodCtx) {
	full := mem.Owner + "." + mem.Name
	if mem.Owner == "System.Diagnostics.Process" && mem.Name == "Start" || mem.Owner == "System.Diagnostics.ProcessStartInfo" && (mem.Name == ".ctor" || mem.Name == "set_FileName") {
		b := s.processKind(mem, ins, i, ctx, m.bits)
		if b != 0 {
			s.set(m, row, b, full)
		}
		return
	}
	if mem.Owner == "System.Type" && (mem.Name == "GetMethod" || mem.Name == "GetProperty" || mem.Name == "GetField") ||
		mem.Owner == "System.Reflection.MethodBase" && mem.Name == "Invoke" {
		s.reflect = true
	}
	for _, r := range apiRules {
		if !ownerMatch(mem.Owner, r.owner) || r.name != "" && !strings.HasPrefix(mem.Name, r.name) {
			continue
		}
		switch r.bit {
		case LoadBytes:
			// Load(byte[]) only: Load(name) finds an assembly the runtime knows, and
			// LoadFile/LoadFrom are the next rules
			if mem.Name != "Load" || len(mem.Types) == 0 || mem.Types[0] != "System.Byte[]" {
				continue
			}
		case Reflect:
			s.reflect = true
			if !stringArg(ins, i) {
				continue // a type or name computed elsewhere: Reflect is noted where strings are
			}
		}
		if r.bit == 0 {
			return // a type that only parses or names things
		}
		for b := r.bit; b != 0; b &= b - 1 {
			s.set(m, row, b&-b, full)
		}
		if r.bit == Upload {
			s.set(m, row, Net, full)
		}
		return
	}
}

// ownerMatch: owner is pattern, or within the namespace pattern ("System.Net.").
func ownerMatch(owner, pattern string) bool {
	if strings.HasSuffix(pattern, ".") {
		return strings.HasPrefix(owner, pattern)
	}
	return owner == pattern
}

// stringArg: the call's last argument is a string constant.
func stringArg(ins []dotnet.Instr, i int) bool { return i > 0 && ins[i-1].Op == 0x72 }

// literalName: the call's first argument, a name, is a string written in the code, and its
// other arguments are bool constants: GetType("A.B", false) finds one type the code names
// (GitHub #95: RimTalk Lucid Chronicle's Assembly.GetType(name, false) was a computed name).
func literalName(mem dotnet.Member, ins []dotnet.Instr, i int) bool {
	if mem.Params < 1 || len(mem.Types) != mem.Params {
		return stringArg(ins, i)
	}
	for _, t := range mem.Types[1:] {
		if t != "System.Boolean" {
			return stringArg(ins, i)
		}
		i--
		if i < 1 || ins[i].Op < 0x15 || ins[i].Op > 0x20 { // ldc.i4.m1 … ldc.i4.8, ldc.i4.s, ldc.i4
			return false
		}
	}
	return stringArg(ins, i)
}

// processKind classifies a Process.Start or ProcessStartInfo: a web page or folder opened, or a
// program started.
func (s *dllScan) processKind(mem dotnet.Member, ins []dotnet.Instr, i int, ctx methodCtx, have Bit) Bit {
	if mem.Owner == "System.Diagnostics.Process" && (mem.Params == 0 || len(mem.Types) > 0 && mem.Types[0] == "System.Diagnostics.ProcessStartInfo") {
		// The ProcessStartInfo was classified where it was made (most often here).
		if have&(OpenURL|OpenFolder|Restart) != 0 && have&Process == 0 {
			return 0
		}
		if ctx.self {
			return Restart
		}
		if ctx.folder {
			return OpenFolder
		}
		if ctx.openURL || ctx.url && have&Net == 0 {
			return OpenURL
		}
		return Process
	}
	if ctx.self {
		return Restart
	}
	// the file is the first argument
	if mem.Params >= 1 && i >= mem.Params {
		at := i - mem.Params
		if mem.Params == 1 {
			at = i - 1
		}
		if k := classifyStart(s.a, ins[at]); k != 0 {
			return k
		}
	}
	switch {
	case ctx.folder:
		return OpenFolder
	case ctx.openURL: // Process.Start(url) with Application.OpenURL as the fallback
		return OpenURL
	case ctx.url && have&Net == 0:
		return OpenURL // "https://steamcommunity.com/…" + id
	}
	return Process
}

// classifyStart: what the instruction that pushes a started file says it is (0 when unknown).
func classifyStart(a *dotnet.Assembly, in dotnet.Instr) Bit {
	switch in.Op {
	case 0x72:
		v := strings.ToLower(strings.TrimSpace(a.UserString(uint32(in.Arg))))
		switch {
		case strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "steam://"):
			return OpenURL
		case v == "explorer.exe" || v == "explorer" || v == "xdg-open" || v == "open":
			return OpenFolder
		}
	case 0x28, 0x6f:
		if mem, ok := a.Member(uint32(in.Arg)); ok {
			switch mem.Name {
			case "get_SaveDataFolderPath", "GetDirectoryName", "get_dataPath", "get_persistentDataPath", "get_RootDir",
				"get_ConfigFolderPath", "FolderUnderSaveData", "get_FullName", "get_ScreenshotFolderPath", "get_ModsConfigFilePath",
				"get_DevModePermanentlyDisabledFilePath", "get_SavedGamesFolderPath", "get_ExternalHistoryFolderPath", "get_RootFolder":
				return OpenFolder
			case "get_Url", "get_URL", "get_url", "get_Link", "get_link":
				return OpenURL
			}
		}
	}
	return 0
}

func constInt(in dotnet.Instr) (int64, bool) {
	switch {
	case in.Op >= 0x16 && in.Op <= 0x1e:
		return int64(in.Op) - 0x16, true
	case in.Op == 0x1f || in.Op == 0x20:
		return in.Arg, true
	}
	return 0, false
}

// str records the string classes of one string of a method. A native function's name that is
// only compared asks for no function: a check that looks for such calls in other Mods holds
// the names too (GitHub #116). Managed names still count, as a comparison is how code finds a
// method to call.
func (s *dllScan) str(m *method, row uint32, str string, compared bool) {
	if b, ok := reflected[reflectedName(str)]; ok && !(compared && b == Inject) {
		s.byName = append(s.byName, byName{row, b, str})
	}
	b := classify(str)
	for _, dec := range decodings(str) {
		if db := classify(dec.text) &^ (SLure | SURL); db != 0 {
			s.set(m, row, db, fmt.Sprintf("%s string decodes to %q", dec.kind, clip(dec.text, 80)))
			s.addStr(dec.text)
		}
		if r, ok := reflected[reflectedName(dec.text)]; ok {
			s.byName = append(s.byName, byName{row, r, dec.text})
		}
	}
	if b == 0 {
		return
	}
	for i := 0; i < 64; i++ {
		x := Bit(1) << i
		if b&x != 0 {
			s.set(m, row, x, fmt.Sprintf("string %q", clip(str, 80)))
		}
	}
	if b&(SURL|SInvite|endpoints|SPayload) != 0 {
		s.addStr(str)
		if len(m.urls) < 4 {
			m.urls = append(m.urls, clip(str, 120))
		}
	}
}

func (s *dllScan) addStr(str string) {
	if len(s.strs) < 200 {
		s.strs[clip(str, 120)] = true
	}
}

// reflectedName is a string as the reflected table looks it up: lower case, without the
// assembly qualification a type name may carry ("System.Diagnostics.Process, System,
// Version=4.0.0.0, …" → "system.diagnostics.process").
func reflectedName(s string) string {
	l := strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexByte(l, ','); i > 0 {
		l = strings.TrimSpace(l[:i])
	}
	return l
}

// decoded is the text a string decodes to, and how it was encoded.
type decoded struct{ kind, text string }

// decodings are the texts a string decodes to by the simple encodings Mods use to hide names
// and addresses (05 §5.7): base64, character codes in decimal ("104,116,116,112") or hex
// ("0x68,0x74" or "68 74 74 70"), and \uXXXX escapes. Each must give printable text.
func decodings(s string) []decoded {
	var out []decoded
	if d, ok := decodeBase64(s); ok {
		out = append(out, decoded{"base64", d})
	}
	if d, ok := decodeCharCodes(s, 10); ok {
		out = append(out, decoded{"character-code", d})
	}
	if d, ok := decodeCharCodes(s, 16); ok {
		out = append(out, decoded{"hex character-code", d})
	}
	if d, ok := decodeEscapes(s); ok {
		out = append(out, decoded{`\u-escaped`, d})
	}
	return out
}

// decodeCharCodes decodes a list of at least four character codes in base (10 or 16)
// separated by commas, semicolons or spaces. In hex each code is 0x-prefixed or two digits.
func decodeCharCodes(s string, base int) (string, bool) {
	if len(s) < 7 || len(s) > 64<<10 {
		return "", false
	}
	if c := s[0]; !(c >= '0' && c <= '9' || c == ' ') {
		return "", false
	}
	toks := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' })
	if len(toks) < 4 {
		return "", false
	}
	var b strings.Builder
	for _, t := range toks {
		digits := t
		if base == 16 {
			if h, ok := strings.CutPrefix(strings.ToLower(t), "0x"); ok {
				digits = h
			} else if len(t) != 2 {
				return "", false
			}
		}
		if len(digits) == 0 || len(digits) > 6 {
			return "", false
		}
		var v rune
		for _, c := range digits {
			var d rune
			switch {
			case c >= '0' && c <= '9':
				d = c - '0'
			case base == 16 && c >= 'a' && c <= 'f':
				d = c - 'a' + 10
			case base == 16 && c >= 'A' && c <= 'F':
				d = c - 'A' + 10
			default:
				return "", false
			}
			v = v*rune(base) + d
		}
		if !printableRune(v) {
			return "", false
		}
		b.WriteRune(v)
	}
	return b.String(), true
}

// decodeEscapes decodes a string with at least two \uXXXX escapes (decoded at run time, as
// Regex.Unescape does; the compiler already decodes those in the source).
func decodeEscapes(s string) (string, bool) {
	if strings.Count(s, `\u`) < 2 || len(s) > 64<<10 {
		return "", false
	}
	var b strings.Builder
	n := 0
	for i := 0; i < len(s); {
		if s[i] == '\\' && i+6 <= len(s) && s[i+1] == 'u' {
			if v, err := strconv.ParseUint(s[i+2:i+6], 16, 32); err == nil {
				if !printableRune(rune(v)) {
					return "", false
				}
				b.WriteRune(rune(v))
				i += 6
				n++
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	if n < 2 {
		return "", false
	}
	return b.String(), true
}

func printableRune(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' || r >= 0x20 && r < 0x7f || r >= 0xa0 && unicode.IsPrint(r)
}

// decodeBase64 decodes a string that is only base64 and gives mostly printable text.
func decodeBase64(s string) (string, bool) {
	if len(s) < 16 || len(s) > 4096 || len(s)%4 != 0 {
		return "", false
	}
	for _, c := range s {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '=') {
			return "", false
		}
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) < 8 {
		return "", false
	}
	printable := 0
	for _, c := range b {
		if c >= 0x20 && c < 0x7f || c == '\n' || c == '\r' || c == '\t' {
			printable++
		}
	}
	if printable*10 < len(b)*9 {
		return "", false
	}
	return string(b), true
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// signs looks for obfuscation: obfuscator markers, unreadable names, encoded strings and
// resources that hide code.
func (s *dllScan) signs() {
	a, d := s.a, s.d
	var marks []string
	names, odd := 0, 0
	for row := uint32(1); row <= uint32(a.TypeCount()); row++ {
		n := a.TypeName(row)
		for _, mk := range obfuscatorMarkers {
			if strings.Contains(n, mk) {
				marks = append(marks, n)
			}
		}
		if n == "<Module>" || strings.Contains(n, "<") {
			continue
		}
		names++
		if unreadable(n) {
			odd++
		}
	}
	for row := uint32(1); row <= uint32(a.MethodCount()); row++ {
		n := a.MethodName(row)
		if strings.HasPrefix(n, ".") || strings.Contains(n, "<") {
			continue
		}
		names++
		if unreadable(n) {
			odd++
		}
	}
	for _, at := range a.Attributes(func(string) bool { return true }) {
		for _, mk := range obfuscatorMarkers {
			if strings.Contains(at.Type, mk) {
				marks = append(marks, at.Type)
			}
		}
	}
	if len(marks) > 0 {
		sort.Strings(marks)
		d.Signs = append(d.Signs, "obfuscator marker "+marks[0])
	}
	if odd >= 10 && odd*10 >= names {
		d.Signs = append(d.Signs, fmt.Sprintf("%d of %d names are unreadable", odd, names))
		d.Bits |= SObfName
	}
	// strings that look encoded
	long, enc := 0, 0
	for _, str := range a.UserStrings() {
		if len(str) < 20 {
			continue
		}
		long++
		if !strings.ContainsAny(str, " \n") && charEntropy(str) > 4.6 {
			enc++
		}
	}
	if enc >= 30 && enc*10 >= long*4 {
		d.Signs = append(d.Signs, fmt.Sprintf("%d of %d long strings look encoded", enc, long))
	}
	for _, r := range a.Resources() {
		if len(r.Data) == 0 {
			continue
		}
		l := strings.ToLower(r.Name)
		var inner []byte
		switch {
		case hasPE(r.Data):
			inner = r.Data
		case strings.HasPrefix(l, "costura.") && strings.HasSuffix(l, ".compressed"):
			inner = inflate(r.Data, flateReader, maxEmbedded)
		case len(r.Data) >= 2 && r.Data[0] == 0x1f && r.Data[1] == 0x8b:
			inner = inflate(r.Data, gzipReader, maxEmbedded)
		case len(r.Data) >= 32<<10 && !mediaMagic(r.Data) && byteEntropy(r.Data) > 7.2:
			d.Signs = append(d.Signs, fmt.Sprintf("resource %s looks encrypted (%d KB)", clip(r.Name, 60), len(r.Data)>>10))
		}
		if hasPE(inner) {
			s.embedded(r.Name, inner)
		}
	}
}

// embedded scans a DLL carried as a resource and adds what it can do to this one: the
// carrying DLL loads it (Costura and similar). Deeper levels are not read.
func (s *dllScan) embedded(name string, b []byte) {
	d := s.d
	if s.depth > 0 {
		d.Incomp = "carries DLLs inside DLLs inside it: not read"
		return
	}
	x := scanDepth(s.ctx, b, s.depth+1)
	if x == nil {
		return
	}
	label := clip(name, 60)
	d.Embedded = append(d.Embedded, label)
	if !x.Managed || x.Incomp != "" {
		d.Signs = append(d.Signs, fmt.Sprintf("resource %s is a program file that could not be read", label))
		return
	}
	if x.Library != "" {
		return
	}
	d.Bits |= x.Bits
	d.ByName |= x.ByName
	for _, sg := range x.Signs {
		d.Signs = append(d.Signs, label+": "+sg)
	}
	for k, l := range x.Evidence {
		for _, e := range l {
			if len(d.Evidence[k]) < evidenceKept {
				d.Evidence[k] = append(d.Evidence[k], "["+label+"] "+e)
			}
		}
	}
	for _, r := range x.Roots {
		r.Method = "[" + label + "] " + r.Method
		d.Roots = append(d.Roots, r)
	}
	for _, r := range x.Letters {
		r.Method = "[" + label + "] " + r.Method
		d.Letters = append(d.Letters, r)
	}
	d.Strings = append(d.Strings, x.Strings...)
}

// unreadable: a name with invisible, control, private-use or combining characters, which
// obfuscators use and people do not (CJK and other letters are readable).
func unreadable(n string) bool {
	for _, r := range n {
		if r == '`' || r == '_' || r == '$' || r == '.' || r == '+' || r == '-' || r == '@' {
			continue
		}
		if unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Co, r) || unicode.Is(unicode.Mn, r) ||
			unicode.Is(unicode.Zs, r) || r >= 0x2000 && r <= 0x2bff || r == unicode.ReplacementChar {
			return true
		}
	}
	return false
}

func hasPE(b []byte) bool {
	if len(b) < 0x40 || b[0] != 'M' || b[1] != 'Z' {
		return false
	}
	off := int(b[0x3c]) | int(b[0x3d])<<8 | int(b[0x3e])<<16 | int(b[0x3f])<<24
	return off > 0 && off+4 <= len(b) && bytes.Equal(b[off:off+4], []byte("PE\x00\x00"))
}

func mediaMagic(b []byte) bool {
	for _, m := range [][]byte{{0x89, 'P', 'N', 'G'}, {0xff, 0xd8, 0xff}, []byte("GIF8"), []byte("PK\x03\x04"), []byte("OggS"),
		[]byte("RIFF"), []byte("DDS "), []byte("ID3"), {0x1f, 0x8b}, []byte("UnityFS"), []byte("\x28\xb5\x2f\xfd"), []byte("BM")} {
		if bytes.HasPrefix(b, m) {
			return true
		}
	}
	return false
}

func flateReader(b []byte) (io.Reader, error) { return flate.NewReader(bytes.NewReader(b)), nil }
func gzipReader(b []byte) (io.Reader, error)  { return gzip.NewReader(bytes.NewReader(b)) }

// inflate returns up to limit bytes of a compressed resource (nil when it does not inflate).
func inflate(b []byte, open func([]byte) (io.Reader, error), limit int64) []byte {
	r, err := open(b)
	if err != nil {
		return nil
	}
	out, _ := io.ReadAll(io.LimitReader(r, limit))
	return out
}

func byteEntropy(b []byte) float64 {
	var c [256]int
	for _, x := range b {
		c[x]++
	}
	e := 0.0
	n := float64(len(b))
	for _, k := range c {
		if k > 0 {
			p := float64(k) / n
			e -= p * math.Log2(p)
		}
	}
	return e
}

func charEntropy(s string) float64 {
	c := map[rune]int{}
	n := 0
	for _, r := range s {
		c[r]++
		n++
	}
	e := 0.0
	for _, k := range c {
		p := float64(k) / float64(n)
		e -= p * math.Log2(p)
	}
	return e
}

// reachDepth is how many calls apart two capabilities may be and still combine: download in
// one method and start in another, both called from a third, are two calls apart. A long path
// through the Mod's whole interface says nothing about one action (05 §5.7 "Call graph").
const reachDepth = 2

// roots computes what each method reaches within reachDepth calls of the DLL's own code and
// keeps one method per distinct set of bits; then what the buttons of each letter or dialog run.
func (s *dllScan) roots() {
	n := len(s.ms)
	own := make([]Bit, n)
	for v := range s.ms {
		own[v] = s.ms[v].bits
	}
	reach := append([]Bit(nil), own...)
	for k := 0; k < reachDepth; k++ {
		next := append([]Bit(nil), own...)
		for v := range s.ms {
			for _, w := range s.ms[v].callees {
				next[v] |= reach[w-1]
			}
		}
		reach = next
	}
	s.reach = reach
	for v, ok := range s.startupMethods() {
		if ok {
			s.d.Startup |= reach[v]
		}
	}
	best := map[Bit]int{}
	for v := 0; v < n; v++ {
		b := reach[v] &^ Letter
		if b&^quiet == 0 || bits.OnesCount64(uint64(b&^quiet)) < 2 {
			continue
		}
		if cur, ok := best[b]; !ok || len(s.ms[v].callees) < len(s.ms[cur].callees) {
			best[b] = v
		}
	}
	keys := make([]Bit, 0, len(best))
	for b := range best {
		keys = append(keys, b)
	}
	sortWidest(keys)
	if len(keys) > rootsKept {
		keys = keys[:rootsKept]
	}
	for _, b := range keys {
		v := best[b]
		s.d.Roots = append(s.d.Roots, Root{Bits: b, Method: s.a.MethodLabel(uint32(v + 1)), Via: s.via([]uint32{uint32(v + 1)}, b)})
	}
	// Letters: the bits a letter's or dialog's buttons reach, with the strings of the method
	// that builds it (its text).
	lb := map[Bit]uint32{}
	for row, acts := range s.letters {
		// What the buttons do comes from their reach; what the letter says (links, invites,
		// "download the fix") only from the strings of the method that builds it and of its
		// buttons, not from code further away.
		b := own[row-1]&stringBits | Letter
		for _, w := range acts {
			b |= reach[w-1]&^stringBits | own[w-1]&stringBits
		}
		if b&(OpenURL|Process) == 0 {
			continue
		}
		if cur, ok := lb[b]; !ok || row < cur {
			lb[b] = row
		}
	}
	keys = keys[:0]
	for b := range lb {
		keys = append(keys, b)
	}
	sortWidest(keys)
	for _, b := range keys {
		row := lb[b]
		starts := append([]uint32{row}, s.letters[row]...)
		s.d.Letters = append(s.d.Letters, Root{Bits: b, Method: s.a.MethodLabel(row), Via: s.via(starts, b), Untrusted: s.untrusted(starts)})
		if len(s.d.Letters) >= rootsKept {
			break
		}
	}
}

// startupMethods marks, by row-1, the methods the game runs at start with no player action:
// the constructors of the Mod's Verse.Mod subclasses (made while Mods load) and the static
// constructors of [StaticConstructorOnStartup] types (run after Defs load).
func (s *dllScan) startupMethods() []bool {
	a := s.a
	out := make([]bool, len(s.ms))
	onStartup := map[uint32]bool{}
	for _, at := range a.AttributesOf(func(t string) bool {
		return t == "Verse.StaticConstructorOnStartup" || t == "Verse.StaticConstructorOnStartupAttribute"
	}) {
		if at.ParentKind == dotnet.ParentType {
			onStartup[at.ParentRow] = true
		}
	}
	var isMod func(row uint32, depth int) bool
	isMod = func(row uint32, depth int) bool {
		base := a.BaseType(row)
		switch {
		case base == "Verse.Mod":
			return true
		case base == "" || depth > 8:
			return false
		}
		if r := a.TypeRow(base); r != 0 && r != row {
			return isMod(r, depth+1)
		}
		return false
	}
	for t := uint32(1); t <= uint32(a.TypeCount()); t++ {
		mod := isMod(t, 0)
		if !mod && !onStartup[t] {
			continue
		}
		for _, x := range a.Methods(t) {
			if x.Row != 0 && int(x.Row) <= len(out) && (mod && x.Name == ".ctor" || onStartup[t] && x.Name == ".cctor") {
				out[x.Row-1] = true
			}
		}
	}
	return out
}

// untrusted: some method within reachDepth of rows holds a web address not on a trusted host.
func (s *dllScan) untrusted(rows []uint32) bool {
	seen := map[uint32]bool{}
	level := rows
	for depth := 0; depth <= reachDepth && len(level) > 0; depth++ {
		var next []uint32
		for _, v := range level {
			if seen[v] {
				continue
			}
			seen[v] = true
			for _, u := range s.ms[v-1].urls {
				if m := reURL.FindString(u); m != "" && !trustedHost(m) || strings.Contains(strings.ToLower(u), "discord.gg") {
					return true
				}
			}
			next = append(next, s.ms[v-1].callees...)
		}
		level = next
	}
	return false
}

// sortWidest puts the sets with the most bits first: they hold the combinations.
func sortWidest(keys []Bit) {
	sort.Slice(keys, func(i, j int) bool {
		ci, cj := bits.OnesCount64(uint64(keys[i])), bits.OnesCount64(uint64(keys[j]))
		if ci != cj {
			return ci > cj
		}
		return keys[i] < keys[j]
	})
}

// via finds, for each bit of b, the nearest method reached from rows (within reachDepth) that
// has it.
func (s *dllScan) via(rows []uint32, b Bit) []string {
	var out []string
	left := b &^ quiet
	seen := map[uint32]bool{}
	level := []uint32{}
	for _, r := range rows {
		if !seen[r] {
			seen[r] = true
			level = append(level, r)
		}
	}
	for depth := 0; depth <= reachDepth && left != 0 && len(level) > 0; depth++ {
		var next []uint32
		for _, v := range level {
			m := &s.ms[v-1]
			if have := m.bits & left; have != 0 {
				for i := 0; i < 64; i++ {
					x := Bit(1) << i
					if have&x != 0 {
						if e, ok := m.ev[x]; ok {
							out = append(out, e)
						}
						left &^= x
					}
				}
			}
			for _, w := range m.callees {
				if !seen[w] && len(seen) < bfsLimit {
					seen[w] = true
					next = append(next, w)
				}
			}
		}
		level = next
	}
	return out
}

// minHash summarises the DLL's method names (type, name, parameter count) for copy detection
// (05 §5.7 "Modified copies").
func (s *dllScan) minHash() {
	a := s.a
	hs := make([]uint64, minHashSize)
	for i := range hs {
		hs[i] = math.MaxUint64
	}
	count := 0
	for t := uint32(1); t <= uint32(a.TypeCount()); t++ {
		tn := a.TypeName(t)
		if strings.Contains(tn, "<") {
			continue
		}
		for _, m := range a.Methods(t) {
			if strings.Contains(m.Name, "<") {
				continue
			}
			h := xxh3.HashString(tn + "::" + m.Name + "/" + fmt.Sprint(m.Params))
			count++
			for i := range hs {
				if x := mix(h ^ seeds[i]); x < hs[i] {
					hs[i] = x
				}
			}
		}
	}
	if count < 20 {
		return // too small to say it is a copy
	}
	s.d.MinHash = make([]uint32, minHashSize)
	for i, h := range hs {
		s.d.MinHash[i] = uint32(h >> 32)
	}
}

var seeds = func() []uint64 {
	out := make([]uint64, minHashSize)
	x := uint64(0x9e3779b97f4a7c15)
	for i := range out {
		x = mix(x + uint64(i))
		out[i] = x
	}
	return out
}()

func mix(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	return x ^ x>>31
}

// Similarity estimates the share of method names two DLLs have in common (0..1; 0 when
// either is too small to compare).
func Similarity(a, b *DLL) float64 {
	if len(a.MinHash) != minHashSize || len(b.MinHash) != minHashSize {
		return 0
	}
	same := 0
	for i := range a.MinHash {
		if a.MinHash[i] == b.MinHash[i] {
			same++
		}
	}
	return float64(same) / minHashSize
}
