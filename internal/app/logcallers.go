package app

import (
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/dotnet"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// Rules from the G7 agent evaluation (spikes/agenteval): who calls failing code is not its
// owner, HugsLib's log upload is not a mod problem, and Harmony 1.x type references name a
// library, not a dependency.

var (
	// The type whose initialisation or construction failed, as the game names it.
	failingTypeRe = regexp.MustCompile("static constructor of ([A-Za-z_][\\w.+`]*)|type initializer for '([^']+)'|instantiating a mod of type ([A-Za-z_][\\w.+]*)|Could not load type of field '([A-Za-z_][\\w.]*)")
	// The assembly the game could not list types of.
	asmTypesRe = regexp.MustCompile(`getting types in assembly ([A-Za-z_][\w.\-]*)|Unable To Get Types For: ([A-Za-z_][\w.\-]*)`)
	// The assembly a scanning Mod or the game says a failure is in: "… while looking for patches in
	// assembly X:", "…, assembly name: X, method: T:M, exception: …". A quoted name ("in assembly
	// 'X, Version=…'") is the assembly a type was looked for in, not the one that failed.
	inAsmRe = regexp.MustCompile(`\bin assembly ([A-Za-z_][\w.\-]*)|\bassembly name: ([A-Za-z_][\w.\-]*)`)
	// .NET (RimWorld 1.7) naming a type it did not find in the assembly it had loaded.
	loadTypeRe = regexp.MustCompile(`Could not load type '([^',\s]+)' from assembly '([^',]+)`)
	// The runtime naming a member it did not find. .NET: "Method not found: 'Void Ns.T.M(Int32)'",
	// "Field not found: 'Ns.T.F'"; Mono: "Method not found: void Ns.T.M(int)". 1: the type,
	// 2: the method, 3: its parameters; 4: the type, 5: the field.
	noMemberRe = regexp.MustCompile(`Method not found: '?(?:[^'(\n]* )?([A-Za-z_][\w.+/]*?)\.(\.?\w+)\(([^)\n]*)\)|Field not found: '(?:[^'(\n]* )?([A-Za-z_][\w.+/]*?)\.(\w+)'`)
	// Harmony naming the patch method for which it was given no target.
	noTargetRe = regexp.MustCompile(`Undefined target method for patch method [^\n]*?([A-Za-z_][\w.+/]*)::\w+\(`)
	// A class a save file names and the game cannot find (Scribe).
	savedClassRe = regexp.MustCompile(`^Could not find class ([A-Za-z_][\w.+]*\.[\w+]+) while resolving node`)
	// A type reference into Harmony 1.x (0Harmony 1.x, namespace Harmony).
	harmony1Re = regexp.MustCompile(`in assembly '0Harmony, Version=1\.|expected class 'Harmony\.`)
	// Harmony's FileLog failing on harmony.log.txt.
	harmonyLogRe = regexp.MustCompile(`(?i)(?:UnauthorizedAccessException|IOException|denied|sharing violation)[^\n]{0,200}harmony\.log\.txt|harmony\.log\.txt[^\n]{0,80}(?:denied|in use)`)
)

// infraCallers are type prefixes of mods that start vanilla flows for the player: HugsLib's
// quickstarter and 1trickPwnyta's Defaults (G6: both named as wrong sources).
var infraCallers = []string{"HugsLib.Quickstart.", "Defaults."}

// dispatchFrames run code they did not write: a mod frame outside them (a profiler, an error
// checker, a loading-screen mod's static-constructor runner) calls into what failed.
var dispatchFrames = map[string]bool{
	"System.Reflection.Assembly.GetTypes":                                           true,
	"System.Reflection.Assembly.GetExportedTypes":                                   true,
	"System.Reflection.RuntimeAssembly.GetTypes":                                    true,
	"System.Runtime.CompilerServices.RuntimeHelpers.RunClassConstructor":            true,
	"System.Runtime.CompilerServices.RuntimeHelpers._RunClassConstructor":           true,
	"System.Activator.CreateInstance":                                               true,
	"Verse.StaticConstructorOnStartupUtility.CallAll":                               true,
	"Verse.ModAssemblyHandler.AssemblyIsUsable":                                     true,
	"Verse.ModAssemblyHandler.ReloadAll":                                            true,
	"Verse.LoadedModManager.CreateModClasses":                                       true,
	"System.Reflection.MonoCMethod.InternalInvoke":                                  true,
	"System.Reflection.RuntimeConstructorInfo.Invoke":                               true,
	"System.RuntimeType.CreateInstanceDefaultCtor":                                  true,
	"System.RuntimeTypeHandle.CreateInstance":                                       true,
	"System.Reflection.Emit.DynamicMethod.CreateDelegate":                           false,
	"HarmonyLib.PatchClassProcessor.Patch":                                          false,
	"HarmonyLib.Harmony.PatchAll":                                                   false,
	"System.Runtime.CompilerServices.RuntimeHelpers.RunModuleConstructor":           true,
	"System.Reflection.RuntimeMethodInfo.Invoke":                                    true,
	"System.Reflection.MethodBase.Invoke":                                           true,
	"System.Reflection.MonoMethod.Invoke":                                           true,
	"System.Reflection.MonoMethod.InternalInvoke":                                   true,
	"System.Reflection.RuntimeMethodInfo.InternalInvoke":                            true,
	"System.Reflection.RuntimeConstructorInfo.InternalInvoke":                       true,
	"System.Reflection.ConstructorInfo.Invoke":                                      true,
	"System.Reflection.Assembly.GetType":                                            false,
	"System.Type.GetType":                                                           false,
	"System.Reflection.Module.GetTypes":                                             true,
	"System.Reflection.RuntimeModule.GetTypes":                                      true,
	"System.Reflection.RuntimeAssembly.GetExportedTypes":                            true,
	"System.AppDomain.GetAssemblies":                                                false,
	"System.Runtime.CompilerServices.RuntimeHelpers.PrepareMethod":                  true,
	"System.Runtime.CompilerServices.RuntimeHelpers.PrepareDelegate":                true,
	"System.Runtime.CompilerServices.RuntimeHelpers.EnsureSufficientExecutionStack": false,
}

// failingTypes are the types the message says failed to initialise or construct.
func failingTypes(msg string) []string {
	var out []string
	for _, m := range failingTypeRe.FindAllStringSubmatch(msg, -1) {
		if t := strings.TrimSpace(m[1] + m[2] + m[3] + m[4]); t != "" {
			out = append(out, strings.TrimSuffix(t, "."))
		}
	}
	return uniqStr(out)
}

// elsewhere applies the messages that say the fault is not where the stack is: in a save, in an
// older copy of a library, or in the assembly the message names.
func (cx *attrCtx) elsewhere(lc *LogCluster, text string) {
	e := lc.First
	// "Could not load reference to T named N": Scribe looks up a def by the name the save file
	// stored. The mod code on the stack is an ExposeData that reads the value back: what is gone
	// is the mod that defined N when the game was saved, not this one.
	if strings.HasPrefix(e.Message, "Could not load reference to ") {
		for _, at := range lc.Attr {
			if at.Role == RoleSource {
				cx.demote(lc, at.Instance, "reads the saved reference back: the save names a def that no enabled Mod provides now, which is not this Mod's defect", false)
			}
		}
	}
	// "Could not find class T while resolving node": the save holds an object of T. When an enabled
	// Mod still loads the assembly named after T's namespace, that Mod dropped T without a
	// stand-in for old saves. A Mod that is gone leaves the same line, and is not named.
	if m := savedClassRe.FindStringSubmatch(e.Message); m != nil && !logs.GameNamespace(m[1]) {
		if ids, via := cx.typeOwners(m[1]); len(ids) == 1 && cx.st.Position(ids[0]) > 0 {
			lc.add(ids[0], RoleSource, fmt.Sprintf("the save holds a %s, which is in this Mod's own namespace (%s), but the game found no such class in it", m[1], via))
		}
	}
	// "Undefined target method for patch method T::M": Harmony was given a patch whose target does
	// not exist in this game or in the Mod it is for. T's Mod made the patch.
	for _, m := range noTargetRe.FindAllStringSubmatch(text, -1) {
		t := strings.ReplaceAll(m[1], "/", "+")
		if cx.library(t) != "" {
			continue // a shared helper's own class: several Mods ship it
		}
		ids, via := cx.typeOwners(t)
		for _, id := range ids {
			lc.add(id, RoleSource, fmt.Sprintf("log message: Harmony found no target for its patch class %s (%s)", m[1], via))
			lc.next(fmt.Sprintf("archo source %s --type %s", cx.st.Ix.Ref(id), outerType(m[1])))
		}
	}
	cx.olderLibrary(lc, text)
	// The message says which assembly the failure is in. A Mod that walks through all loaded
	// assemblies (an error checker, a compatibility scan) writes such a line about someone
	// else's: its own frames are on the stack only because it was looking.
	if name := failedAssembly(e.Message); name != "" {
		own := cx.assemblyOwners(name)
		for _, id := range own {
			lc.add(id, RoleSource, fmt.Sprintf("loads %s.dll, the assembly the message says the failure is in", name))
			lc.next(fmt.Sprintf("archo source %s", cx.st.Ix.Ref(id)))
		}
		for _, at := range lc.Attr {
			if at.Role == RoleSource && !slices.Contains(own, at.Instance) {
				cx.demote(lc, at.Instance, "reports a failure inside "+name+".dll, which is not its own", false)
			}
		}
	}
}

// olderLibrary explains "Could not load type 'T' from assembly 'A'" when an enabled Mod's A does
// have T: .NET keeps the first assembly it loads under a name, so a Mod earlier in the list that
// bundles an older A (its own 0Harmony.dll, say) replaced the newer one for everybody. That Mod
// is the source; the code that asked for T was built against the right A and only fails first.
// When the copy loaded first is the newer one, T is a type the library dropped, and the code
// that still asks for it is at fault as before. "Method not found" and "Field not found" for a
// member of a type of A are the same case, one level down.
func (cx *attrCtx) olderLibrary(lc *LogCluster, text string) {
	culprits := map[string]bool{}
	for _, m := range loadTypeRe.FindAllStringSubmatch(text, -1) {
		if gameAssembly(m[2]) {
			continue
		}
		t := strings.ReplaceAll(m[1], "+", ".")
		for _, id := range cx.types(t) {
			if cx.st.Position(id) == 0 {
				continue
			}
			sh, why, prov := cx.shadowing(t, id)
			if sh == "" {
				continue
			}
			first, asked := cx.openAssembly(sh, m[2]), cx.openAssembly(id, m[2])
			if first == nil || asked == nil || CompareVersions(first.Identity().Version, asked.Identity().Version) > 0 {
				continue
			}
			lc.add(sh, RoleSource, why)
			lc.add(id, RoleMentioned, prov)
			lc.next("archo mod " + cx.st.Ix.Ref(sh))
			culprits[sh] = true
		}
	}
	for _, m := range noMemberRe.FindAllStringSubmatch(text, -1) {
		t, member := m[1]+m[4], m[2]+m[5]
		if gameFrame(t) {
			continue
		}
		if sh, why := cx.olderMember(strings.ReplaceAll(t, "/", "+"), member); sh != "" {
			lc.add(sh, RoleSource, why)
			lc.next("archo mod " + cx.st.Ix.Ref(sh))
			culprits[sh] = true
		}
	}
	if len(culprits) == 0 {
		return
	}
	lc.olderCopy = true
	for _, at := range lc.Attr {
		if at.Role == RoleSource && !culprits[at.Instance] {
			cx.demote(lc, at.Instance, "asks for what the library's newer copy has: it fails because an older copy was loaded first", true)
		}
	}
}

// olderMember finds the enabled Mod whose copy of t's library loads first and lacks member,
// while a later Mod's copy, of the same version or newer, has it ("" when none). Copies are
// compared under one file name: a library shipped under another name is another assembly.
func (cx *attrCtx) olderMember(t, member string) (inst, why string) {
	owners, _ := cx.a.Store.TypeOwners(t)
	copies := map[string][]string{} // file name without .dll, lower → enabled Mods
	for _, o := range owners {
		if cx.st.Position(o[0]) > 0 {
			f := path.Base(filepath.ToSlash(o[1]))
			f = strings.ToLower(strings.TrimSuffix(f, path.Ext(f)))
			copies[f] = append(copies[f], o[0])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(copies)) {
		ids := copies[name]
		slices.SortFunc(ids, func(a, b string) int { return cx.st.Position(a) - cx.st.Position(b) })
		if inst != "" && cx.st.Position(inst) <= cx.st.Position(ids[0]) {
			continue
		}
		first := cx.openAssembly(ids[0], name)
		if first == nil {
			continue
		}
		if ft := first.APIType(t); ft == nil || ft.Names[member] {
			continue
		}
		for _, id := range ids[1:] {
			a := cx.openAssembly(id, name)
			if a == nil {
				continue
			}
			if at := a.APIType(t); at != nil && at.Names[member] && CompareVersions(first.Identity().Version, a.Identity().Version) <= 0 {
				inst = ids[0]
				why = fmt.Sprintf("ships a %s.dll without %s.%s and loads before %s (list position %d < %d), whose copy has it: the game keeps the first", first.Identity().Name, t, member, cx.st.Ix.Ref(id), cx.st.Position(ids[0]), cx.st.Position(id))
				break
			}
		}
	}
	return inst, why
}

// openAssembly opens a Mod's own copy of an assembly, shared libraries that the analysis skips
// (0Harmony.dll) included (nil when it has none).
func (cx *attrCtx) openAssembly(inst, name string) *dotnet.Assembly {
	a, _ := cx.assemblyFile(inst, name)
	return a
}

// frameDLLRe is the DLL that a .NET frame gives for its method.
var frameDLLRe = regexp.MustCompile(` in ([^\\/:*?"<>|]+)\.dll:token 0x`)

// ownFileRe is an exception about a file or a program on this computer.
var ownFileRe = regexp.MustCompile(`\b(?:FileNotFoundException|DirectoryNotFoundException|Win32Exception)\b`)

// frameDLL is the only enabled Mod with the DLL that a frame names. It says whose code ran when
// the type itself is not known: the player's copy of the Mod is another version than the one here.
func (cx *attrCtx) frameDLL(fr logs.Frame) []string {
	if m := frameDLLRe.FindStringSubmatch(fr.Text); m != nil {
		if ids := cx.assemblyOwners(m[1]); len(ids) == 1 {
			return ids
		}
	}
	return nil
}

// assemblyFile is openAssembly with the path of the file.
func (cx *attrCtx) assemblyFile(inst, name string) (*dotnet.Assembly, string) {
	m := cx.st.Ix.ByID[inst]
	if m == nil {
		return nil, ""
	}
	asms, _ := cx.a.Store.Assemblies(inst)
	for _, as := range asms {
		file := path.Base(filepath.ToSlash(as.File))
		if !strings.EqualFold(strings.TrimSuffix(file, path.Ext(file)), name) {
			continue
		}
		p := filepath.Join(cx.st.Ix.ModDir(m), filepath.FromSlash(as.File))
		if a := cx.openDLL(p); a != nil {
			return a, p
		}
	}
	return nil, ""
}

// failedAssembly is the Mod assembly the message says the failure is in ("" when none).
func failedAssembly(msg string) string {
	m := inAsmRe.FindStringSubmatch(msg)
	if m == nil {
		return ""
	}
	name := strings.TrimRight(m[1]+m[2], ".-")
	if name == "" || gameAssembly(name) {
		return ""
	}
	return strings.TrimSuffix(name, ".dll")
}

// typeOwners maps a type the game names to mods: its declaring type, else (when the type is
// not in the analysis facts) an enabled mod loading an assembly named after its namespace
// (WorldSearchDistance.Main → WorldSearchDistance.dll).
func (cx *attrCtx) typeOwners(t string) ([]string, string) {
	t = strings.ReplaceAll(t, "+", ".")
	if ids := cx.ran(t); len(ids) > 0 {
		return ids, "type " + t
	}
	if i := strings.LastIndexByte(t, '.'); i > 0 {
		if ids := cx.ran(t[:i]); len(ids) > 0 {
			return ids, "type " + t[:i]
		}
	}
	parts := strings.Split(t, ".")
	for n := len(parts) - 1; n >= 1; n-- {
		ns := strings.Join(parts[:n], ".")
		if ids := cx.assemblyOwners(ns); len(ids) > 0 {
			return ids, "its assembly " + ns + ".dll holds namespace " + ns
		}
	}
	return nil, ""
}

// assemblyOwners are the enabled mods whose loaded folders hold <name>.dll.
func (cx *attrCtx) assemblyOwners(name string) []string {
	if cx.asmMemo == nil {
		cx.asmMemo = map[string][]string{}
		for _, e := range cx.st.List {
			m := cx.st.Ix.ByID[e.Instance]
			if m == nil || cx.official(m.ID) {
				continue
			}
			asms, _ := cx.a.Store.Assemblies(m.ID)
			for _, as := range asms {
				if as.Skipped {
					continue
				}
				base := strings.ToLower(strings.TrimSuffix(path.Base(filepath.ToSlash(as.File)), path.Ext(as.File)))
				cx.asmMemo[base] = append(cx.asmMemo[base], m.ID)
			}
		}
	}
	return uniqStr(cx.asmMemo[strings.ToLower(name)])
}

// callerRules runs after the frame and message rules of attributeCluster.
//
//   - The message names the failing type ("Error in static constructor of X", "type initializer
//     for 'X'", "instantiating a mod of type X"): X's owner is the source; a mod that is only on
//     the stack below it (Loading Progress running every static constructor, Mod Error Checker
//     listing types) calls into it and is only mentioned. When X maps to no mod, the callers
//     are still not the source (G6: 7 of 11 wrong sources were such callers).
//   - A mod frame outside a dispatch frame (Assembly.GetTypes, RunClassConstructor,
//     Activator.CreateInstance …) called into other code: it is mentioned, not the source.
//   - HugsLib's log upload (HugsLib.Logs.*) failing in the network is not a Mod's defect; the same
//     code failing to find or open the log file is HugsLib's.
func (cx *attrCtx) callerRules(lc *LogCluster) {
	e := lc.First
	text := e.Message + "\n" + strings.Join(e.Extra, "\n")
	owners := map[string]bool{}
	named := failingTypes(text)
	for _, t := range named {
		ids, via := cx.typeOwners(t)
		if len(ids) == 0 { // the type is new or gone in the copy here: the DLL its frame names
			for _, fr := range e.Frames {
				if strings.ReplaceAll(fr.Type, "+", ".") == strings.ReplaceAll(t, "+", ".") && len(ids) == 0 {
					ids, via = cx.frameDLL(fr), "the DLL its frame names"
				}
			}
		}
		for _, id := range ids {
			if cx.official(id) {
				continue
			}
			owners[id] = true
			lc.add(id, RoleSource, fmt.Sprintf("log message: %s failed to initialise (%s)", t, via))
			lc.next(fmt.Sprintf("archo source %s --type %s", cx.st.Ix.Ref(id), outerType(t)))
		}
		if len(ids) == 0 {
			if na := cx.notAnalysed(); na != "" {
				lc.Details = append(lc.Details, fmt.Sprintf("failing type %s: owner unknown, %s", t, na))
			} else {
				lc.Details = append(lc.Details, fmt.Sprintf("failing type %s: no enabled mod's analysed assemblies define it (search_files / find_mods for its namespace)", t))
			}
		}
	}
	// Mod frames outside a dispatch frame are callers.
	callers := map[string]string{}
	inner := true
	for i, fr := range e.Frames {
		target := fr.Type + "." + fr.Method
		if dispatchFrames[target] {
			inner = false
			continue
		}
		if inner || logs.GameNamespace(fr.Type) {
			continue
		}
		for _, id := range cx.ran(fr.Type) {
			if _, ok := callers[id]; !ok {
				callers[id] = fmt.Sprintf("log frame %d %s calls into the failing code (below %s on the stack): a caller, not the owner", i+1, target, "a reflection/initialisation frame")
			}
		}
	}
	if len(named) > 0 {
		// Every frame mod that does not own the failing type is a caller.
		for _, fr := range e.Frames {
			if logs.GameNamespace(fr.Type) {
				continue
			}
			for _, id := range cx.ran(fr.Type) {
				if !owners[id] {
					if _, ok := callers[id]; !ok {
						callers[id] = fmt.Sprintf("log frame %s.%s: on the stack of %s's initialisation, not its owner", fr.Type, fr.Method, strings.Join(named, ", "))
					}
				}
			}
		}
	}
	for id, why := range callers {
		if owners[id] {
			continue
		}
		cx.demote(lc, id, why, false)
	}
	cx.elsewhere(lc, text)
	// Infrastructure that runs vanilla flows for the player (HugsLib's quickstarter, Defaults
	// applying default policies): the vanilla code it starts fails on someone else's data (G6).
	for _, fr := range e.Frames {
		if logs.GameNamespace(fr.Type) {
			continue
		}
		for _, p := range infraCallers {
			if strings.HasPrefix(fr.Type, p) {
				for _, id := range cx.ran(fr.Type) {
					cx.demote(lc, id, fmt.Sprintf("log frame %s.%s runs a vanilla flow (quickstart / default settings); the vanilla code it starts failed on data from elsewhere", fr.Type, fr.Method), false)
				}
			}
		}
		break // only the topmost mod frame
	}
	// Harmony's debug log file cannot be written: the machine, not a mod.
	if harmonyLogRe.MatchString(text) {
		for _, at := range lc.Attr {
			if at.Role == RoleSource {
				cx.demote(lc, at.Instance, "Harmony could not write its debug log (harmony.log.txt): a file-permission problem on this machine with Harmony debug logging on, not this mod's defect", true)
			}
		}
		lc.Details = append(lc.Details, "harmony.log.txt cannot be written (access denied / in use): Harmony debug logging is on and the Desktop (or the log folder) is protected; every mod that patches then fails the same way. Fix the folder permission (e.g. Windows Controlled Folder Access) or turn Harmony debug logging off")
	}
	// HugsLib's log upload.
	upload := false
	for _, fr := range e.Frames {
		if strings.HasPrefix(fr.Type, "HugsLib.Logs.") {
			upload = true
		}
	}
	if upload && !ownFileRe.MatchString(text) {
		for _, at := range lc.Attr {
			if at.Role == RoleSource {
				cx.demote(lc, at.Instance, "HugsLib's log upload failed (HugsLib.Logs on the stack): a network or paste-service problem, not a mod's", true)
			}
		}
		lc.Details = append(lc.Details, "HugsLib's log upload failed (the request to the paste service): no mod is at fault; ignore it or upload again")
	}
	// A library the system lacks (the native Linux 1.7 game's crash at start): the package.
	if pkg := logs.MissingPackage(text); pkg != "" {
		lc.Details = append(lc.Details, logs.InstallPackage(pkg))
	}
}

// demote makes a source candidate a mentioned one, with the reason. Without force only a
// source that rests on stack frames alone is demoted: a message prefix, a file path or a
// def it defines is the mod's own evidence.
func (cx *attrCtx) demote(lc *LogCluster, id, why string, force bool) {
	for _, at := range lc.Attr {
		if at.Instance != id {
			continue
		}
		if at.Role == RoleSource && !force {
			for _, ev := range at.Evidence {
				if !strings.HasPrefix(ev, "log frame ") && !strings.HasPrefix(ev, "log harmony:") {
					return
				}
			}
		}
		if at.Role == RoleSource {
			at.Role = RoleMentioned
		}
		at.Evidence = append(at.Evidence, why)
	}
}

// assemblyRules: the game could not list the types of an assembly ("getting types in
// assembly X", "Unable To Get Types For: X") or a type reference points into Harmony 1.x.
// It returns true when the missing-type providers must not be listed as dependencies.
func (cx *attrCtx) assemblyRules(lc *LogCluster) (skipProviders bool) {
	e := lc.First
	text := e.Message + "\n" + strings.Join(e.Extra, "\n")
	if harmony1Re.MatchString(text) {
		skipProviders = true
		lc.Details = append(lc.Details, "the type belongs to Harmony 1.x (0Harmony 1.x, namespace Harmony): an assembly built against Harmony 1 cannot be loaded under RimWorld 1.6's Harmony 2, and the game skips it. Mods that bundle an old 0Harmony.dll are not a missing dependency. The failing assembly is the one named in the ReflectionTypeLoadException line next to this one")
	}
	ms := asmTypesRe.FindAllStringSubmatch(text, -1)
	if len(ms) == 0 && (skipProviders || strings.Contains(text, "from typeref")) && cx.lf != nil {
		// The type-load error names the type; the next lines name the assembly
		// ("ReflectionTypeLoadException getting types in assembly AchtungMod").
		lc.wholeLog = true
		for _, x := range cx.lf.Entries {
			if x.Line > e.Line && x.Line <= e.Line+40 {
				if m := asmTypesRe.FindStringSubmatch(x.Message); m != nil {
					ms = append(ms, m)
					break
				}
			}
		}
	}
	for _, m := range ms {
		name := m[1] + m[2]
		if name == "" || gameAssembly(name) {
			continue
		}
		ids := cx.assemblyOwners(name)
		for _, id := range ids {
			lc.add(id, RoleSource, fmt.Sprintf("loads %s.dll, the assembly whose types could not be listed", name))
			lc.next(fmt.Sprintf("archo harmony --mod %s", cx.st.Ix.Ref(id)))
		}
		if len(ids) == 0 {
			// Who ships it anywhere (inactive version folders, disabled mods)?
			files, _ := cx.a.Store.InstanceFiles(cx.st.Ix.Env.GameID, "%"+name+".dll")
			var where []string
			var keys []string
			for id := range files {
				keys = append(keys, id)
			}
			sort.Strings(keys)
			for _, id := range keys {
				for _, rel := range files[id] {
					if strings.EqualFold(path.Base(filepath.ToSlash(rel)), name+".dll") && cx.st.Ix.ByID[id] != nil {
						where = append(where, fmt.Sprintf("%s %s (%s)", cx.st.Ix.Ref(id), rel, map[bool]string{true: "enabled, folder not loaded for this game version", false: "not enabled"}[cx.st.Position(id) > 0]))
						break
					}
				}
			}
			d := fmt.Sprintf("assembly %s: no enabled mod loads %s.dll from the folders the game reads for this version", name, name)
			if len(where) > 0 {
				d += "; installed copies: " + strings.Join(where, ", ")
			}
			lc.Details = append(lc.Details, d+". The player's copy of some mod differs (an old version folder or a stray DLL): no listed mod can be named from this line")
		}
	}
	return skipProviders
}

// nearMessages are up to 4 log messages before and 3 after e (other entries, clipped).
func nearMessages(lf *logs.File, e *logs.Entry) []string {
	// An entry only the companion log has (06 §7) has no place in Player.log: nothing is
	// near it, and such entries are near nothing.
	if lf == nil || e == nil || e.Line <= 0 {
		return nil
	}
	return nearMessagesAt(lf, slices.Index(lf.Entries, e))
}

// nearMessagesAt is nearMessages for the entry at idx in lf.Entries (-1: none).
func nearMessagesAt(lf *logs.File, idx int) []string {
	if idx < 0 {
		return nil
	}
	e := lf.Entries[idx]
	if e.Line <= 0 {
		return nil
	}
	var out []string
	add := func(x *logs.Entry, mark string) {
		if x.Line <= 0 || x.Line < e.Line-30 || x.Line > e.Line+30 || x.Message == e.Message {
			return
		}
		m := x.Message
		if len(m) > 200 {
			m = m[:197] + "..."
		}
		if n := logs.KnownNoise(x.Message); n != nil {
			m += "  (known noise: " + n.Label + ")"
		}
		out = append(out, fmt.Sprintf("%s:%d %s", mark, x.Line, m))
	}
	// A transpiler's IL listing says nothing about the error (MCP review P13): skip it and
	// look further, within the same 30 lines.
	var before []int
	for i := idx - 1; i >= 0 && len(before) < 4; i-- {
		x := lf.Entries[i]
		if x.Line > 0 && x.Line < e.Line-30 {
			break
		}
		if !logs.ILDump(x.Message) {
			before = append(before, i)
		}
	}
	for _, i := range slices.Backward(before) {
		add(lf.Entries[i], "before")
	}
	for i, n := idx+1, 0; i < len(lf.Entries) && n < 3; i++ {
		x := lf.Entries[i]
		if x.Line > e.Line+30 {
			break
		}
		if !logs.ILDump(x.Message) {
			add(lf.Entries[i], "after")
			n++
		}
	}
	return out
}
