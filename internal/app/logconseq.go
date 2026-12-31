package app

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/dotnet"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// Consequences of a Def file that failed to load (06 §3). "Exception loading def from file
// F" means every def F defines is missing from the game, so each later "Could not resolve
// cross-reference … named X" for one of them, and the config checks that then read a null
// stat ("defines the stat base  more than once", the stat's name empty), are the same fault.
// They are marked as consequences of that cluster and listed under it, instead of standing
// as dozens of clusters whose referrers look like suspects (MCP eval h1: one misspelled
// class in a patch to Core's Stats_Basics_General.xml gave 64 clusters, and the 1,000-line
// one named five mods that merely use the Beauty stat).

var (
	defFileExcRe = regexp.MustCompile(`^Exception loading def from file ([^\s:]+\.xml)`)
	// The game prints the stat's label; a stat that did not load prints nothing.
	nullStatRe = regexp.MustCompile(`^Config error in \S+: defines the stat base  more than once`)
	resolveRe  = regexp.MustCompile(`^Error while resolving references for def (\S+): System\.NullReferenceException`)
)

func (cx *attrCtx) consequences(rep *LogReport) {
	defer cx.nullDefFields(rep) // after the lost files: a reference can follow from one
	var files []string
	for _, lc := range rep.Clusters {
		if m := defFileExcRe.FindStringSubmatch(lc.First.Message); m != nil {
			files = append(files, m[1])
		}
	}
	cx.loadFileDefs(files)
	for _, root := range rep.Clusters {
		m := defFileExcRe.FindStringSubmatch(root.First.Message)
		if m == nil || root.ConsequenceOf != "" {
			continue
		}
		ds := cx.fileDefs[m[1]]
		if len(ds) == 0 {
			continue
		}
		lost := map[string]string{} // defName → def type
		var names []string
		stats, trees := false, false
		for _, d := range ds {
			if _, ok := lost[d.DefName]; !ok {
				names = append(names, d.Type+"/"+d.DefName)
			}
			lost[d.DefName] = d.Type
			stats = stats || d.Type == "StatDef"
			trees = trees || d.Type == "ThinkTreeDef"
		}
		var ids []string
		lines := 0
		for _, lc := range rep.Clusters {
			if lc == root || lc.ConsequenceOf != "" || lc.Consequences > 0 {
				continue
			}
			why := ""
			if lc.Class == logs.ClassXrefMissing {
				if typ, name, ok := xrefName(lc.First.Message); ok && lost[name] != "" && lost[name] == typ[strings.LastIndexByte(typ, '.')+1:] {
					why = lost[name] + " " + name + " does not exist"
				}
			} else if stats && nullStatRe.MatchString(lc.First.Message) {
				why = "a stat it defines is null here (the stat's name is empty)"
			} else if trees && nullSubtree(lc.First) {
				why = "a think tree it defines is null where this one uses it as a sub-tree"
			} else if trees && unsetKeyRe.MatchString(lc.First.Message) && lostSubtree(rep, lost) != "" {
				why = "the tree's nodes got no keys: its sub-tree " + lostSubtree(rep, lost) + " does not exist"
			}
			if why == "" {
				continue
			}
			lc.ConsequenceOf = root.ID
			lc.Details = append([]string{fmt.Sprintf("consequence of log:%s: %s failed to load, so %s", root.ID, m[1], why)}, lc.Details...)
			if !strings.HasPrefix(lc.First.Message, "Failed to find ") {
				inheritSource(lc, root)
			}
			lc.Confidence, lc.Why = finding.Possible, "consequence of log:"+root.ID
			ids = append(ids, "log:"+lc.ID)
			lines += lc.Count
		}
		if len(ids) == 0 {
			continue
		}
		root.Consequences, root.ConsequentLines = len(ids), lines
		sort.Strings(names)
		root.Details = append(root.Details, fmt.Sprintf("consequences: %d lines in %d clusters (%s): %s failed to load, so its defs are missing (%s)",
			lines, len(ids), sampleList(ids, 6), m[1], sampleList(names, 8)))
	}
}

// unsetKeyRe is the check of a think tree whose nodes all have the key they start with (-2). The
// game gives them their keys after the tree has resolved its sub-trees; with one missing that
// fails, and the check then says so once for every kind of node.
var unsetKeyRe = regexp.MustCompile(`^Config error in \S+: Two ThinkNodes have the same unique save key -2 `)

// lostSubtree is a lost think tree that the log says a sub-tree node did not get.
func lostSubtree(rep *LogReport, lost map[string]string) string {
	for _, lc := range rep.Clusters {
		if lc.Class != logs.ClassXrefMissing || !strings.Contains(lc.First.Message, "found to give to Verse.AI.ThinkNode_Subtree") {
			continue
		}
		if _, name, ok := xrefName(lc.First.Message); ok && lost[name] == "ThinkTreeDef" {
			return name
		}
	}
	return ""
}

// loadFileDefs puts the enabled Mods' defs of the def files named names into fileDefs. The names
// of a whole log are asked for together: each pass over the facts costs about the same for one
// name as for hundreds.
func (cx *attrCtx) loadFileDefs(names []string) {
	var ask []string
	for _, n := range names {
		if _, ok := cx.fileDefs[n]; !ok {
			ask = append(ask, n)
		}
	}
	if len(ask) == 0 {
		return
	}
	on := map[string]bool{}
	for _, e := range cx.st.List {
		if e.Instance != "" {
			on[e.Instance] = true
		}
	}
	ds, err := cx.a.Store.DefsInFiles(ask, on)
	if err != nil {
		return
	}
	if cx.fileDefs == nil {
		cx.fileDefs = map[string][]analyze.DefFact{}
	}
	for _, n := range ask {
		cx.fileDefs[n] = ds[n]
	}
}

// giveRe is a reference that a def's field did not get: 1 the kind of the missing def, 3 the kind
// and 4 the name of the def whose field stays null. tokenRe is the end of a .NET frame
// (RimWorld 1.7): 1 the method's token, 2 the IL offset.
var (
	giveRe = regexp.MustCompile(`No ([\w.]+) named (\S+) found to give to ([\w.+]+) ([^\s(]+)`)
	// noClassRe is a ThingDef without its class: the game's own check says it, or the parent that
	// would have given the class was not found. 1 or 2 is the def's name.
	noClassRe = regexp.MustCompile(`^Config error in ([^\s:]+): has null thingClass|^(?:XML error: )?Could not find parent node named "[^"]*" for node "ThingDef"[^\n]*?<defName>([^<\s]+)</defName>`)
	tokenRe   = regexp.MustCompile(`:token 0x6([0-9a-fA-F]{6})\+0x([0-9a-fA-F]+)\s*$`)
)

// nullDefFields finds the errors of Mod code that met a def with an empty field. When a def that
// field F of def X should point to is not in the game, the game says so ("No T named N found to
// give to D X"), leaves F null and goes on. Code that walks through all defs of kind D and reads
// F without a check then throws, though X's Mod is at fault. A .NET frame names the method and
// the instruction: when that statement dereferences a field of a D that holds a T, the error
// follows from the reference of the Mod that loads first, as defs are kept in load order. The
// game's own code on a def (PawnKindDef.RaceProps) throws the same way for its caller (06 §3).
func (cx *attrCtx) nullDefFields(rep *LogReport) {
	type gap struct{ holder, kind string }
	gaps := map[gap]*LogCluster{}
	pos := map[gap]int{}
	for _, lc := range rep.Clusters {
		if lc.Class != logs.ClassXrefMissing {
			continue
		}
		m := giveRe.FindStringSubmatch(lc.First.Message)
		if m == nil {
			continue
		}
		// The list position of the first Mod that defines the def with the empty field.
		p := len(cx.st.List) + 1
		ds, _ := cx.defsNamed(m[4], false)
		for _, d := range ds {
			if at := cx.st.Position(d.Instance); at > 0 && at < p && strings.HasSuffix(m[3], d.Type) {
				p = at
			}
		}
		g := gap{m[3], m[1]}
		if old := gaps[g]; old == nil || p < pos[g] || p == pos[g] && lc.First.Line < old.First.Line {
			gaps[g], pos[g] = lc, p
		}
	}
	// The first ThingDef without a class: the game keeps defs in the order of the list.
	var bare *LogCluster
	bareDef, barePos := "", 0
	for _, lc := range rep.Clusters {
		m := noClassRe.FindStringSubmatch(lc.First.Message)
		if m == nil {
			continue
		}
		ds := cx.enabledDefs(m[1] + m[2])
		if len(ds) == 0 {
			continue
		}
		if p := cx.st.Position(ds[len(ds)-1].Instance); bare == nil || p < barePos {
			bare, bareDef, barePos = lc, m[1]+m[2], p
		}
	}
	if len(gaps) == 0 && bare == nil {
		return
	}
	for _, lc := range rep.Clusters {
		// the innermost exception; a static constructor's is on a line below the message
		ms := excTypeRe.FindAllStringSubmatch(lc.First.Message+"\n"+strings.Join(lc.First.Extra, "\n"), -1)
		if lc.ConsequenceOf != "" || lc.Consequences > 0 || len(ms) == 0 || !nullExc(ms[len(ms)-1][1]) {
			continue
		}
		for _, f := range cx.nullFields(lc.First) {
			root, why := gaps[gap{f.Owner, f.Type}], ""
			if f.Name == "thingClass" && f.Type == "System.Type" {
				root, why = bare, bareDef+" has no thingClass"
			}
			if root == nil || root == lc || root.First.Line > lc.First.Line {
				continue
			}
			if why == "" {
				m := giveRe.FindStringSubmatch(root.First.Message)
				why = fmt.Sprintf("%s.%s of %s is null, as %s does not exist", f.Owner[strings.LastIndexByte(f.Owner, '.')+1:], f.Name, m[4], m[2])
			}
			for root.ConsequenceOf != "" { // the reference failed because a def file did
				i := slices.IndexFunc(rep.Clusters, func(x *LogCluster) bool { return x.ID == root.ConsequenceOf })
				if i < 0 {
					break
				}
				root = rep.Clusters[i]
			}
			lc.ConsequenceOf = root.ID
			lc.Details = append([]string{"consequence of log:" + root.ID + ": " + why}, lc.Details...)
			root.Consequences++
			root.ConsequentLines += lc.Count
			root.Details = append(root.Details, "consequence: log:"+lc.ID+", where "+why)
			inheritSource(lc, root)
			lc.Confidence, lc.Why = finding.Possible, "consequence of log:"+root.ID
			break
		}
	}
}

// handedOn reports a frame of the game's code that threw at a value it was given, or that gave such
// a value on to callee: what it was given is up to the frame that called it.
func (cx *attrCtx) handedOn(fr logs.Frame, callee string) bool {
	m := tokenRe.FindStringSubmatch(fr.Text)
	if m == nil || !gameFrame(fr.Type) {
		return false
	}
	a := cx.openDLL(GameAssemblyPath(cx.st))
	if a == nil {
		return false
	}
	_, params, _ := frameSig(fr.Text)
	rows := a.FindMethods(fr.Type, strings.TrimSuffix(fr.Method, "[T]"), len(params))
	if len(rows) != 1 {
		return false
	}
	off, _ := strconv.ParseInt(m[2], 16, 32)
	if callee == "" {
		ds, _ := a.DerefsAt(rows[0], int(off))
		return len(ds) == 1 && ds[0].Value.Kind == dotnet.ShParam
	}
	for _, s := range a.CallSitesOf(rows[0], callee, func(dotnet.Member) bool { return true }) {
		if s.Off >= int(off) {
			return slices.ContainsFunc(s.Args, func(v dotnet.Shape) bool { return v.Kind == dotnet.ShParam })
		}
	}
	return false
}

// nullExc reports an exception about a value that is null.
func nullExc(t string) bool {
	return strings.HasSuffix(t, "NullReferenceException") || strings.HasSuffix(t, "ArgumentNullException")
}

// nullFields lists the fields the statement where e was thrown dereferences, when the frame gives
// its token and the installed game or Mod DLL still has that method.
//
// A null that a method of the runtime's own library refuses (an ArgumentNullException from
// Dictionary.ContainsKey) was passed by the frame that called it: the fields it passes.
func (cx *attrCtx) nullFields(e *logs.Entry) []dotnet.FieldInfo {
	i := slices.IndexFunc(e.Frames, func(fr logs.Frame) bool { return !fr.Caller })
	if i < 0 {
		return nil
	}
	callee := ""
	for ; i < len(e.Frames) && i < 5 && (strings.HasPrefix(e.Frames[i].Type, "System.") || cx.handedOn(e.Frames[i], callee)); i++ {
		callee = strings.TrimSuffix(e.Frames[i].Method, "[T]")
	}
	if i == len(e.Frames) || e.Frames[i].Caller {
		return nil
	}
	fr := e.Frames[i]
	m := tokenRe.FindStringSubmatch(fr.Text)
	if m == nil {
		return nil
	}
	typ, _, _ := strings.Cut(fr.Type, ".<") // a lambda's class: the type it is written in
	var dlls []string
	if gameFrame(fr.Type) {
		dlls = append(dlls, GameAssemblyPath(cx.st))
	} else if !logs.GameNamespace(fr.Type) {
		owners, _ := cx.a.Store.TypeOwners(typ)
		for _, o := range owners {
			if mod := cx.st.Ix.ByID[o[0]]; mod != nil && cx.st.Position(o[0]) > 0 {
				dlls = append(dlls, filepath.Join(cx.st.Ix.ModDir(mod), filepath.FromSlash(o[1])))
			}
		}
	}
	n, _ := strconv.ParseUint(m[1], 16, 32)
	off, _ := strconv.ParseInt(m[2], 16, 32)
	for _, p := range dlls {
		if p == "" {
			continue
		}
		a := cx.openDLL(p)
		if a == nil {
			continue
		}
		row := uint32(n)
		if name := a.MethodName(row); name == "" || !strings.Contains(fr.Text, "."+name+"(") {
			// Another version of the DLL: the method by its name, when that is clear.
			_, params, _ := frameSig(fr.Text)
			rows := a.FindMethods(fr.Type, fr.Method, len(params))
			if len(rows) != 1 {
				continue
			}
			row = rows[0]
		}
		if callee != "" {
			return a.FieldsPassedAt(row, int(off), callee)
		}
		out := a.FieldsReadAt(row, int(off))
		// A small method that got the class of a def (GenTypes.SameOrSubclassOf) is inlined too.
		for _, f := range a.FieldsPassedAt(row, int(off), "") {
			if f.Type == "System.Type" {
				out = append(out, f)
			}
		}
		for _, g := range a.GettersAt(row, int(off)) {
			in := a
			if a.TypeRow(g.Owner) == 0 {
				if in = cx.openDLL(GameAssemblyPath(cx.st)); in == nil {
					continue
				}
			}
			if rows := in.FindMethods(g.Owner, g.Name, 0); len(rows) == 1 {
				out = append(out, in.FieldsReadAt(rows[0], 0)...)
			}
		}
		return out
	}
	return nil
}

// nullClasses finds the errors of defs without their worker class. The game reads a class name in
// a def's field (WorkGiverDef.giverClass) at load; when no such type is there it says "Could not
// find a type named T" and leaves the field null. The def's getter later gives the null to
// Activator.CreateInstance, which throws, often far from any Mod's code. The Mod whose XML has
// one of the types the log reports missing in that very field is looked for (06 §2).
func (cx *attrCtx) nullClasses(clusters []*LogCluster) []*refQuery {
	lost := map[string]bool{}
	var hits []*LogCluster
	for _, lc := range clusters {
		for _, t := range slices.Concat(lc.missingTypes, lc.offTypes) {
			lost[t] = true
		}
		for t := range lc.typeProvided {
			lost[t] = true
		}
		if ms := excTypeRe.FindAllStringSubmatch(lc.First.Message+"\n"+strings.Join(lc.First.Extra, "\n"), -1); len(ms) > 0 && nullExc(ms[len(ms)-1][1]) {
			hits = append(hits, lc)
		}
	}
	if len(lost) == 0 {
		return nil
	}
	var qs []*refQuery
	for _, lc := range hits {
		field, over := "", false
		if !hasSource(lc) {
			field = cx.nullClassField(lc.First)
		}
		if field == "" {
			// Mod code that walks through all defs and reads the class of each (ThingDef.thingClass).
			for _, f := range cx.nullFields(lc.First) {
				if f.Type == "System.Type" && logs.GameNamespace(f.Owner) {
					field, over = f.Name, true
					break
				}
			}
		}
		if field != "" {
			lc.wholeLog = true // the types come from other clusters
			lc.Details = append(lc.Details, "the def's "+field+" is null: the log also reports types that were not found, and the Mod whose XML has one of them there is looked for")
			qs = append(qs, &refQuery{lc: lc, field: field, names: slices.Sorted(maps.Keys(lost)), over: over})
		}
	}
	return qs
}

// nullClassField is the field of a def whose value the def's own method gave to
// Activator.CreateInstance, when that call threw e; "" otherwise.
func (cx *attrCtx) nullClassField(e *logs.Entry) string {
	for i, fr := range e.Frames {
		if fr.Caller || !strings.HasPrefix(fr.Type, "System.") || i > 3 {
			return ""
		}
		if fr.Type != "System.Activator" || fr.Method != "CreateInstance" || i+1 == len(e.Frames) {
			continue
		}
		def := e.Frames[i+1]
		if def.Type == "System.Activator" {
			continue
		}
		c, ok := cx.code(def)
		if !ok || !strings.HasSuffix(def.Type, "Def") {
			return ""
		}
		for _, s := range c.asm.CallSitesOf(c.row, "CreateInstance", func(m dotnet.Member) bool { return m.Owner == "System.Activator" }) {
			if len(s.Args) > 0 && s.Args[0].Kind == dotnet.ShField {
				_, name, _ := strings.Cut(s.Args[0].Member, "::")
				return name
			}
		}
		return ""
	}
	return ""
}

// nullSubtree reports "Error while resolving references for def X" thrown where a think tree
// reads the tree another one is included as: ThinkNode_Subtree.ResolveSubnodes uses its
// treeDef unchecked, which is null only when that ThinkTreeDef is not in the game. X itself,
// and the Mod that defines it, have no fault.
func nullSubtree(e *logs.Entry) bool {
	return resolveRe.MatchString(e.Message) && len(e.Frames) > 0 && e.Frames[0].Type == "Verse.AI.ThinkNode_Subtree" && e.Frames[0].Method == "ResolveSubnodes"
}

// inheritSource gives a consequence the source of the failure it follows from. Mods found
// for the consequence itself use the lost def rightly and are only mentioned (06 §3). A def
// that code asks for by name at run time ("Failed to find … named") is left out: the log does
// not show who asked, and asking without a check is a fault of its own.
func inheritSource(lc, root *LogCluster) {
	src := map[string]bool{}
	for _, at := range root.Attr {
		if at.Role == RoleSource {
			src[at.Instance] = true
		}
	}
	if len(src) == 0 {
		return
	}
	for _, at := range lc.Attr {
		if at.Role == RoleSource && !src[at.Instance] {
			at.Role = RoleMentioned
		}
	}
	for _, at := range root.Attr {
		if src[at.Instance] {
			lc.add(at.Instance, RoleSource, "is the source of log:"+root.ID+", which this error follows from")
		}
	}
	lc.order()
}

// sampleList is up to n items joined, with "+k more".
func sampleList(ss []string, n int) string {
	if len(ss) <= n {
		return strings.Join(ss, ", ")
	}
	return strings.Join(ss[:n], ", ") + fmt.Sprintf(" +%d more", len(ss)-n)
}

// DefFileFailed names the cluster of the player's newest log that says the def file base
// failed to load ("log:E3"), from the cached report only (as a mod page reads the log); ""
// when there is none or the log was not analysed yet. get_def uses it: the definition is
// there, but the game did not load it.
func (a *App) DefFileFailed(st *LoadoutState, base string) string {
	cur, prev := a.LogPaths(st)
	p := cur
	if p == "" {
		p = prev
	}
	if p == "" {
		return ""
	}
	old := a.LogCacheOnly
	a.LogCacheOnly = true
	defer func() { a.LogCacheOnly = old }()
	rep, err := a.AnalyzeLog(p)
	if err != nil {
		return ""
	}
	for _, lc := range rep.Clusters {
		if m := defFileExcRe.FindStringSubmatch(lc.First.Message); m != nil && strings.EqualFold(m[1], base) {
			return "log:" + lc.ID
		}
	}
	return ""
}
