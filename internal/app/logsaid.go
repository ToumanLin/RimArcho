package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// What the text of an error says about whose it is (06 §3). A Mod that loads, checks or draws
// other Mods' content catches their failures and writes whose they are: its own frames are then
// on the stack only because it was at work.

var (
	// fromModRe is a sentence that gives the Mod by its display name: … from mod 'NAME'.
	fromModRe = regexp.MustCompile(`\b(?:from|in|of|by) mod ['"]([^'"\n]{2,80})['"]`)
	// aboutRe is the game on a fault in a Mod's About.xml.
	aboutRe = regexp.MustCompile(`(?:^|\] )Mod (.{2,120}) dependency \([\w.-]+\) needs to have <downloadUrl>`)
	// failedPkgRe is a failure word, what failed, a colon: "Exception loading a.b: …".
	failedPkgRe = regexp.MustCompile(`(?i)\b(?:exception|error|failed|failure)\b[^:\n]{0,60}?[\s'"\[(]([a-z0-9_]+(?:\.[a-z0-9_]+)+)['"\])]?:\s`)
	// mismatchRe is the runtime comparing a reference with the type: A holds the reference.
	mismatchRe = regexp.MustCompile(`Could not load type '[^',\s]+' from assembly '([^',]+)[^'\n]*' due to value type mismatch`)
	twiceRe    = regexp.MustCompile(`Could not load file or assembly '([^',]+), Version=([\d.]+)[^'\n]*'\. Assembly with same name is already loaded`)
	keysRe     = regexp.MustCompile(`Key binding conflict: (\w+) and (\w+) are both bound to (\w+)`)
	// memoryRe is no memory left, on the computer or on its graphics card. "exceeded supported
	// range" is the same exception for a text or an array that no computer could hold: a defect.
	memoryRe = regexp.MustCompile(`\bErrorOutOf(?:Device|Host)Memory\b|\bOutOfMemoryException: (?:Out of memory|Insufficient memory|Exception of type)`)
)

// messageSays applies what the text says, after all rules that read the stack.
func (cx *attrCtx) messageSays(lc *LogCluster) {
	head := lc.First.Message
	text := head + "\n" + strings.Join(lc.First.Extra, "\n")
	if memoryRe.MatchString(text) {
		for _, at := range lc.Attr {
			if at.Role == RoleSource {
				cx.demote(lc, at.Instance, "asked for memory when there was none left: who asks last is not what filled it", true)
			}
		}
		return
	}
	if m := keysRe.FindStringSubmatch(head); m != nil {
		cx.keyConflict(lc, m[1], m[2], m[3])
		return
	}
	if m := twiceRe.FindStringSubmatch(text); m != nil {
		cx.loadedTwice(lc, m[1], m[2])
		return
	}
	if m := mismatchRe.FindStringSubmatch(text); m != nil {
		if own := cx.assemblyOwners(m[1]); len(own) == 1 {
			cx.onlySource(lc, own[0], "its "+m[1]+".dll was built when the type named was a class and is now a struct, or the other way round", "met "+m[1]+".dll, which does not fit this version of the game")
		}
		return
	}
	m := fromModRe.FindStringSubmatch(head)
	if m == nil {
		m = aboutRe.FindStringSubmatch(head)
	}
	if m != nil {
		if id := cx.oneMod(cx.byName[strings.ToLower(m[1])]); id != "" {
			cx.onlySource(lc, id, "log message says it is about this Mod", "reports a failure of another Mod, which its message names")
		}
		return
	}
	if m := failedPkgRe.FindStringSubmatch(head); m != nil && (!hasSource(lc) || walks(lc.First)) {
		if id := cx.oneMod(cx.byPkg[strings.TrimSuffix(strings.ToLower(m[1]), "_steam")]); id != "" {
			cx.onlySource(lc, id, "log message says that this Mod ("+m[1]+") failed", "reports a failure of another Mod, which its message names")
			return
		}
	}
	// "[ModName] …" where the Mod is called "Mod Name", or the tag is its code's namespace.
	if m := bracketRe.FindStringSubmatch(head); m != nil && !hasSource(lc) && len(cx.byName[strings.ToLower(m[1])]) == 0 {
		if id := cx.taggedMod(lc, m[1]); id != "" {
			cx.yieldFirst(lc, id, RoleSource, "log message prefix ["+m[1]+"] is this Mod's tag")
			return
		}
	}
	// "NAME could not start its part": the Mod on the stack that begins the sentence with its own
	// name reports itself.
	if hasSource(lc) {
		return
	}
	for _, at := range lc.Attr {
		m := cx.st.Ix.ByID[at.Instance]
		if m == nil || at.Role != RoleMentioned || cx.official(m.ID) || len(m.Name) < 5 || len(head) <= len(m.Name) {
			continue
		}
		if strings.EqualFold(head[:len(m.Name)], m.Name) && strings.ContainsRune(" :", rune(head[len(m.Name)])) {
			at.Role = RoleSource
			at.Evidence = append([]string{"log message begins with this Mod's name"}, at.Evidence...)
			return
		}
	}
}

// taggedMod is the Mod among those the cluster lists whose name, without spaces and signs, is the
// tag, or whose code on the stack is in the namespace the tag names.
func (cx *attrCtx) taggedMod(lc *LogCluster, tag string) string {
	tag = squash(tag)
	if len(tag) < 4 {
		return ""
	}
	inNS := map[string]bool{}
	for _, fr := range lc.First.Frames {
		if ns, _, ok := strings.Cut(fr.Type, "."); ok && squash(ns) == tag && !logs.GameNamespace(fr.Type) {
			for _, id := range cx.ran(fr.Type) {
				inNS[id] = true
			}
		}
	}
	id := ""
	for _, at := range lc.Attr {
		m := cx.st.Ix.ByID[at.Instance]
		if m == nil || cx.official(m.ID) || cx.st.Position(m.ID) == 0 || squash(m.Name) != tag && !inNS[m.ID] {
			continue
		}
		if id != "" {
			return ""
		}
		id = m.ID
	}
	return id
}

// squash is the letters and digits of a name, in lower case.
func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// oneMod is the only enabled Mod of ms that is not the game's ("" for none or several).
func (cx *attrCtx) oneMod(ms []*store.Mod) string {
	id := ""
	for _, m := range ms {
		if cx.official(m.ID) || cx.st.Position(m.ID) == 0 || m.ID == id {
			continue
		}
		if id != "" {
			return ""
		}
		id = m.ID
	}
	return id
}

// onlySource makes one Mod the source and everyone else at most mentioned.
func (cx *attrCtx) onlySource(lc *LogCluster, id, ev, others string) {
	for _, at := range lc.Attr {
		if at.Role == RoleSource && at.Instance != id {
			cx.demote(lc, at.Instance, others, true)
		}
	}
	cx.yieldFirst(lc, id, RoleSource, ev)
}

// keyConflict: the game warns when two commands have the same key. The keys are the defaults in
// the KeyBindingDefs (MainTab_X: the hotkey of the tab X) until the player changes one. When a
// Mod's command has the key by default and the other command is the game's own, it is that Mod's;
// between two Mods nobody is, and a key the player set is nobody's either.
func (cx *attrCtx) keyConflict(lc *LogCluster, a, b, key string) {
	var ids []string
	for _, name := range []string{a, b} {
		ds := cx.enabledDefs(name)
		if tab, ok := strings.CutPrefix(name, "MainTab_"); ok && len(ds) == 0 {
			ds = cx.enabledDefs(tab)
		}
		ds = slices.DeleteFunc(ds, func(d analyze.DefFact) bool { return d.Type != "KeyBindingDef" && d.Type != "MainButtonDef" })
		if len(ds) == 0 {
			return // made in code: whose it is is not known
		}
		d := ds[len(ds)-1]
		if cx.official(d.Instance) {
			continue
		}
		if m := cx.st.Ix.ByID[d.Instance]; m == nil || !defHasText(filepath.Join(cx.st.Ix.ModDir(m), filepath.FromSlash(d.File)), d.Type, d.Line, key) {
			return
		}
		if !slices.Contains(ids, d.Instance) {
			ids = append(ids, d.Instance)
		}
	}
	if len(ids) != 1 {
		for _, id := range ids {
			lc.add(id, RoleMentioned, "gives one of the two commands the key "+key)
		}
		return
	}
	cx.onlySource(lc, ids[0], "gives its command the key "+key+", which another command has already", "only wrote the warning")
}

// loadedTwice: the game loads every Mod's DLLs in list order into one place, where a name fits one
// file. A later copy that is the same file is taken as loaded; one that differs is refused, and
// that Mod runs with the first copy. The first refused copy of that version is the one reported.
func (cx *attrCtx) loadedTwice(lc *LogCluster, name, version string) {
	// All of them, also the well-known API DLLs that the analysis leaves out.
	var own []string
	for _, m := range cx.enabledMods() {
		if a, _ := cx.assemblyFile(m.ID, name); a != nil {
			own = append(own, m.ID)
		}
	}
	if len(own) < 2 {
		return
	}
	_, p := cx.assemblyFile(own[0], name)
	first, err := os.ReadFile(p)
	if err != nil {
		return
	}
	for _, id := range own[1:] {
		a, p := cx.assemblyFile(id, name)
		if a == nil || a.Identity().Version != version {
			continue
		}
		if b, err := os.ReadFile(p); err != nil || bytes.Equal(b, first) {
			continue
		}
		lc.add(id, RoleSource, fmt.Sprintf("ships %s.dll %s, which was refused: %s loads first and has another copy", name, version, cx.st.Ix.ByID[own[0]].Name))
		lc.add(own[0], RoleMentioned, "its "+name+".dll loads first")
		return
	}
}

// defHasText reports an element of the def that starts on that line with this very text.
func defHasText(file, typ string, line int, text string) bool {
	found := false
	xmlRefs(defBytes(file, typ, line), func(_, s []byte, _ bool, _ int) { found = found || string(s) == text })
	return found
}
