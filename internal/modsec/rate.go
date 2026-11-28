package modsec

import (
	"fmt"
	"sort"
	"strings"
)

// Level rates what a Mod can do (05 §5.7). It follows combinations of capabilities: one
// capability alone is information. It is not a verdict: "can" is not "did".
type Level string

const (
	None    Level = ""        // nothing found
	Info    Level = "info"    // capabilities that combine into no risk
	Unknown Level = "unknown" // nothing found, but part of the Mod could not be read
	Medium  Level = "medium"
	High    Level = "high"
)

func (l Level) rank() int {
	switch l {
	case Info:
		return 1
	case Unknown:
		return 2
	case Medium:
		return 3
	case High:
		return 4
	}
	return 0
}

// AtLeast reports whether l is at least m.
func (l Level) AtLeast(m Level) bool { return l.rank() >= m.rank() }

// Rules: each is one finding code security.<rule> (05 §4.3).
const (
	RuleDownloadRun = "download-run"
	RuleDataTheft   = "data-theft"
	RuleExfil       = "exfil"
	RuleInjection   = "injection"
	RulePersistence = "persistence"
	RuleFakeLetter  = "fake-letter"
	RulePrograms    = "program-files"
	RuleHiddenCode  = "hidden-code"
	RuleKnownBad    = "known-bad"     // app: the known-bad list
	RuleCopy        = "modified-copy" // app: a near copy of another Mod's DLL with more capabilities
)

// Hit is one rule a Mod meets.
type Hit struct {
	Rule     string   `json:"rule"`
	Level    Level    `json:"level"`
	Claim    string   `json:"claim"` // "can …", without the Mod's name
	Evidence []string `json:"evidence,omitempty"`
	Files    []string `json:"files,omitempty"` // the DLLs or files it comes from
	Bits     Bit      `json:"bits,omitempty"`
}

const evidencePerHit = 6

// capBits are what the details line shows: code capabilities and the strings that matter.
const capBits = Net | Upload | Process | OpenURL | LoadBytes | LoadFile | Inject | Hook | Registry | Credentials | Letter |
	sensitive | SWebhook | STelegramBot | SAutostart | SDefender

type rater struct {
	r    *Report
	hits map[string]*Hit
	// capped: the highest level the DLL being rated can give, and why ("" = no cap)
	capped Level
	note   string
}

func (x *rater) add(rule string, lv Level, claim, file string, bits Bit, ev ...string) {
	if x.capped != "" && lv.rank() > x.capped.rank() {
		lv = x.capped
		ev = append(ev, x.note)
	}
	h := x.hits[rule]
	if h == nil {
		h = &Hit{Rule: rule, Level: lv, Claim: claim}
		x.hits[rule] = h
	} else if lv.rank() > h.Level.rank() {
		h.Level, h.Claim = lv, claim
	}
	h.Bits |= bits
	if file != "" && !contains(h.Files, file) {
		h.Files = append(h.Files, file)
	}
	for _, e := range ev {
		if len(h.Evidence) < evidencePerHit && !contains(h.Evidence, e) {
			h.Evidence = append(h.Evidence, e)
		}
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// rate fills the report's Hits, Level and Caps.
func (r *Report) rate() {
	x := &rater{r: r, hits: map[string]*Hit{}}
	incomplete := len(r.Incomplete) > 0
	letterOpens := false // some code shows a letter whose button opens a page
	loader := false      // a DLL the game loads can load other DLLs
	for i, f := range r.DLLs {
		if d := r.DLLOf(i); d != nil && d.Library == "" && loadedByGame(f.Rel, d) && d.Bits&(LoadFile|LoadBytes) != 0 {
			loader = true
		}
	}
	for i, f := range r.DLLs {
		d := r.DLLOf(i)
		if d == nil || d.Library != "" {
			continue
		}
		if gameAssembly(d.Name) {
			continue // the game never loads a Mod's copy of its own assemblies
		}
		if d.Incomp != "" {
			incomplete = true
		}
		r.Caps |= d.Bits & capBits
		x.capped = Level("")
		if !loadedByGame(f.Rel, d) && !loader {
			// Outside Assemblies/ (a build folder, a backup): run only if something loads it.
			x.capped = Medium
			x.note = f.Rel + " is not in an Assemblies folder: the game does not load it by itself"
		}
		for _, root := range d.Roots {
			x.root(f.Rel, root)
		}
		for _, l := range d.Letters {
			if x.letter(f.Rel, l) {
				letterOpens = true
			}
		}
		x.dll(f.Rel, d)
		x.capped, x.note = "", ""
	}
	x.files()
	x.texts(letterOpens)
	for _, h := range x.hits {
		r.Hits = append(r.Hits, *h)
	}
	sort.Slice(r.Hits, func(i, j int) bool {
		if a, b := r.Hits[i].Level.rank(), r.Hits[j].Level.rank(); a != b {
			return a > b
		}
		return r.Hits[i].Rule < r.Hits[j].Rule
	})
	r.Level = None
	if len(r.Hits) > 0 {
		r.Level = r.Hits[0].Level
	}
	if !r.Level.AtLeast(Medium) {
		switch {
		case incomplete:
			r.Level = Unknown
		case r.Caps != 0 && r.Level == None:
			r.Level = Info
		}
	}
}

// loadedByGame: the game loads DLLs from Assemblies folders (05 §1); other copies run only when
// some loaded code loads them.
func loadedByGame(rel string, d *DLL) bool {
	segs := strings.Split(strings.ToLower(rel), "/")
	for _, s := range segs[:len(segs)-1] {
		if s == "assemblies" {
			return true
		}
	}
	return false
}

// gameAssembly: an assembly name the game has loaded before any Mod, so a Mod's copy of it is
// never loaded (05 §5.3 asm.duplicate-name: an assembly name already loaded is not loaded again).
func gameAssembly(name string) bool {
	l := strings.ToLower(name)
	switch l {
	case "assembly-csharp", "assembly-csharp-firstpass", "mscorlib", "system", "system.core", "system.xml", "mono.security", "netstandard":
		return true
	}
	return l == "unityengine" || strings.HasPrefix(l, "unityengine.") && strings.HasSuffix(l, "module")
}

func via(root Root) []string {
	return append([]string{"from " + root.Method}, root.Via...)
}

// root applies the call-graph rules to one set of bits a method reaches.
func (x *rater) root(file string, root Root) {
	b := root.Bits
	has := func(m Bit) bool { return b&m != 0 }
	// What was downloaded must be what runs: a download to a file and a start, or bytes
	// downloaded and loaded as code. The network and a start alone (an "open folder" button
	// and an update check) are information.
	switch {
	case has(Download) && has(WriteFile) && has(Process|LoadFile), has(SPayload) && has(Net) && has(Process):
		x.add(RuleDownloadRun, High, "can download files and start programs", file, b, via(root)...)
	case has(Download) && has(LoadBytes|LoadFile):
		x.add(RuleDownloadRun, High, "can download code and load it", file, b, via(root)...)
	}
	switch {
	case has(SShell) && has(Process) && has(Download):
		x.add(RuleDownloadRun, High, "can download files and run command shells", file, b, via(root)...)
	case has(SShell) && has(Process):
		x.add(RuleDownloadRun, Medium, "can run command shells", file, b, via(root)...)
	}
	if has(sensitive|Credentials) && has(Net|endpoints) {
		x.add(RuleDataTheft, High, "can read where "+where(b)+" keep logins, and can send data over the network", file, b, via(root)...)
	}
	if has(SPaste|SFileHost|STunnel|SRawIP) && has(Net) {
		x.add(RuleExfil, Medium, "exchanges data with "+endpointName(b), file, b, via(root)...)
	}
	if has(SAutostart) && has(Process|Registry) {
		x.add(RulePersistence, High, "can make a program start with Windows", file, b, via(root)...)
	}
}

// letter applies the fake-letter rule to one letter or dialog whose buttons open a page or
// start a program. It reports whether one opens a page or starts a program.
func (x *rater) letter(file string, l Root) bool {
	b := l.Bits
	has := func(m Bit) bool { return b&m != 0 }
	lure := has(SLure | SPayload | endpoints)
	switch {
	case has(Process) && has(SURL|SPayload|Net|SLure):
		x.add(RuleFakeLetter, High, "can show a letter or dialog whose button starts a program", file, b, via(l)...)
	case has(OpenURL) && lure && has(SURL|SInvite|SPayload) && (l.Untrusted || has(SPayload|endpoints)):
		x.add(RuleFakeLetter, High, "can show a letter or dialog that sends players to a download", file, b, via(l)...)
	case has(OpenURL) && lure && has(SURL|SInvite):
		x.add(RuleFakeLetter, Medium, "can show a letter or dialog that sends players to a download on a known site", file, b, via(l)...)
	case has(OpenURL) && has(SInvite):
		x.add(RuleFakeLetter, Medium, "can show a letter or dialog whose button opens an invite link", file, b, via(l)...)
	case has(Process):
		x.add(RuleFakeLetter, Medium, "can show a letter or dialog whose button starts a program", file, b, via(l)...)
	}
	return has(OpenURL | Process)
}

// dll applies the rules that need no call path.
func (x *rater) dll(file string, d *DLL) {
	ev := func(b Bit) []string {
		var out []string
		for i := 0; i < 64; i++ {
			if bb := Bit(1) << i; b&bb != 0 {
				out = append(out, d.Evidence[bitKey(bb)]...)
			}
		}
		return out
	}
	if d.Bits&(SWebhook|STelegramBot) != 0 {
		x.add(RuleExfil, High, "holds a "+endpointName(d.Bits&(SWebhook|STelegramBot))+" address: a common way to send stolen data", file, d.Bits, ev(SWebhook|STelegramBot)...)
	}
	if d.Bits&Inject != 0 {
		x.add(RuleInjection, High, "can write into other programs' memory", file, d.Bits, ev(Inject)...)
	}
	if d.Bits&Hook != 0 {
		lv := Medium
		if d.Bits&Net != 0 {
			lv = High
		}
		x.add(RuleInjection, lv, "can read the keyboard outside the game", file, d.Bits, ev(Hook)...)
	}
	if d.Bits&SDefender != 0 {
		x.add(RulePersistence, High, "can add Windows Defender exclusions", file, d.Bits, ev(SDefender)...)
	} else if d.Bits&SAutostart != 0 {
		x.add(RulePersistence, Medium, "names where Windows starts programs from", file, d.Bits, ev(SAutostart)...)
	}
	if d.Bits&(sensitive|Credentials) != 0 && x.hits[RuleDataTheft] == nil {
		x.add(RuleDataTheft, Medium, "names where "+where(d.Bits)+" keep logins", file, d.Bits, ev(sensitive|Credentials)...)
	}
	signs := append([]string(nil), d.Signs...)
	if d.ByName&(Net|Process|Credentials|Inject) != 0 {
		signs = append(signs, "calls "+strings.Join((d.ByName&(Net|Process|Credentials|Inject)).Names(), ", ")+" by name, out of plain sight")
	}
	if len(signs) > 0 && d.Bits&LoadBytes != 0 {
		signs = append(signs, ev(LoadBytes)...)
	}
	if len(signs) > 0 {
		lv, claim := Medium, "hides part of its code"
		if d.Bits&Net != 0 && (len(d.Signs) > 0 || d.ByName&Net != 0) {
			lv, claim = High, "hides part of its code and uses the network"
		}
		x.add(RuleHiddenCode, lv, claim, file, d.Bits, signs...)
	}
	if d.Incomp != "" {
		x.r.incomplete(file + ": " + d.Incomp)
	}
}

// files rates the folder's programs, scripts and shortcuts. Scripts and shortcuts alone are
// common leftovers of building a Mod (build.bat, a shortcut to the game): only what they run
// counts.
func (x *rater) files() {
	for _, p := range x.r.Programs {
		switch p.Kind {
		case "disguised":
			x.add(RulePrograms, High, "holds a program disguised as another file", p.Rel, 0, fmt.Sprintf("%s is a Windows program named .%s", p.Rel, p.Detail))
		case "script", "shortcut":
			if p.Bits&(Net|Process) == Net|Process || p.Bits&(SDefender|endpoints|SPayload) != 0 {
				x.add(RulePrograms, High, "holds a script or shortcut that downloads or runs programs", p.Rel, p.Bits, p.Rel+": "+p.Detail)
			}
		case "program":
			x.add(RulePrograms, Medium, "holds programs", p.Rel, 0, p.Rel)
		case "native":
			x.r.incomplete(p.Rel + ": native code: not read")
		}
	}
}

// texts rates the XML texts with links: a letter text that sends players to a download.
func (x *rater) texts(letterOpens bool) {
	for _, t := range x.r.Texts {
		if !t.Letter || t.Bits&(SURL|SInvite|SPayload) == 0 {
			continue
		}
		if t.Bits&(SLure|SPayload) == 0 && !(t.Bits&SInvite != 0 && letterOpens) {
			continue
		}
		lv := Medium
		if letterOpens && t.Bits&(SLure|SPayload|SInvite) != 0 {
			lv = High
		}
		claim := "has letter or dialog text that sends players to a download"
		if t.Bits&(SLure|SPayload) == 0 {
			claim = "has letter or dialog text with an invite, and code that opens links from letters"
		}
		x.add(RuleFakeLetter, lv, claim, t.Rel, t.Bits, fmt.Sprintf("%s:%d <%s>: %q", t.Rel, t.Line, t.Tag, clip(t.Text, 120)))
	}
}

func where(b Bit) string {
	var out []string
	for _, x := range []struct {
		b Bit
		s string
	}{{SBrowser, "browsers"}, {SDiscord, "Discord"}, {SSteam, "Steam"}, {STelegram, "Telegram"}, {SWallet, "crypto wallets"}, {Credentials, "Windows"}} {
		if b&x.b != 0 {
			out = append(out, x.s)
		}
	}
	if len(out) == 0 {
		return "programs"
	}
	return strings.Join(out, ", ")
}

func endpointName(b Bit) string {
	var out []string
	for _, x := range []struct {
		b Bit
		s string
	}{{SWebhook, "Discord webhook"}, {STelegramBot, "Telegram bot"}, {SPaste, "a paste site"}, {SFileHost, "a file host"}, {STunnel, "a tunnel or dynamic DNS host"}, {SRawIP, "a numeric web address"}} {
		if b&x.b != 0 {
			out = append(out, x.s)
		}
	}
	return strings.Join(out, " and ")
}
