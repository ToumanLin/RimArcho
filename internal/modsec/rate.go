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
	RuleKnownBad    = "known-bad"     // app: the known-bad list
	RuleCopy        = "modified-copy" // app: a near copy of another Mod's DLL with more capabilities
	RuleChain       = "blockchain"    // a public blockchain API and the network: a way to hide a server's address
	RuleMemoryRun   = "memory-run"    // native code placed in memory and called by pointer: a program that is never a file
	// RuleNetwork is no rule: app's worth-knowing item for a Mod whose code uses the network
	// (Report.Net), never counted and never a warning
	RuleNetwork = "network"
)

// NetUse is how a Mod's loaded code uses the network (Report.Net): what the worth-knowing
// item says (05 §5.7).
type NetUse string

const (
	NetNone    NetUse = ""
	NetUses    NetUse = "network" // some code uses the network
	NetAtStart NetUse = "startup" // code the game runs at start reaches the network
)

// Hit is one rule a Mod meets.
type Hit struct {
	Rule     string   `json:"rule"`
	Level    Level    `json:"level"`
	Claim    string   `json:"claim"` // "can …", without the Mod's name
	Evidence []string `json:"evidence,omitempty"`
	Files    []string `json:"files,omitempty"` // the DLLs or files it comes from
	Bits     Bit      `json:"bits,omitempty"`
	// Hidden: a DLL behind it hides part of its code (obfuscator, calls by name): not a
	// finding by itself, it makes this one more likely (05 §5.7)
	Hidden bool `json:"hidden,omitempty"`
}

const evidencePerHit = 6

// capBits are what the details line shows: code capabilities and the strings that matter.
const capBits = Net | Upload | Process | OpenURL | LoadBytes | LoadFile | Inject | Hook | Registry | Credentials | Letter |
	sensitive | SWebhook | STelegramBot | SAutostart | SDefender | SChain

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
		// the evidence of the higher level comes first
		h.Level, h.Claim, h.Evidence = lv, claim, nil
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
	r.Hits, r.Caps, r.Net, r.Libs = nil, 0, NetNone, r.libraries()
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
		if d.Bits&Net != 0 && (loadedByGame(f.Rel, d) || loader) {
			switch {
			case d.Startup&Net != 0 && loadedByGame(f.Rel, d):
				r.Net = NetAtStart
			case r.Net == NetNone:
				r.Net = NetUses
			}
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
		if signs := hidden(d); len(signs) > 0 {
			for _, h := range x.hits {
				if contains(h.Files, f.Rel) && !h.Hidden {
					h.Hidden = true
					h.Evidence = append(h.Evidence, signs[0])
				}
			}
		}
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

// The levels (05 §5.7 "Level"). High is evidence clean Mods do not produce: a file downloaded
// and then started or loaded, login stores read and sent, autostart or Defender changes, an
// exfiltration address with data sent, writes into other programs' memory, a keyboard read
// and sent, a program disguised as another file. Medium is the same evidence with a missing
// link that clean Mods still do not produce (login stores and the network without a send; a
// letter text with a program link). Everything else is information: the network, starting
// programs, command shells, numeric addresses, dialog buttons that start programs, invites,
// obfuscation. Obfuscation is never a finding: it marks other findings (Hit.Hidden).

// root applies the call-graph rules to one set of bits a method reaches.
func (x *rater) root(file string, root Root) {
	b := root.Bits
	has := func(m Bit) bool { return b&m != 0 }
	// What was downloaded must be what runs: a download to a file and a start or a load,
	// bytes downloaded and loaded as code, a program link and a start with a file written,
	// a command shell started with a download.
	switch {
	case has(Download) && has(WriteFile) && has(Process|LoadFile), has(SPayload) && has(Download|Net) && has(WriteFile) && has(Process):
		x.add(RuleDownloadRun, High, "can download files and start programs", file, b, via(root)...)
	case has(Download) && has(LoadBytes|LoadFile):
		x.add(RuleDownloadRun, High, "can download code and load it", file, b, via(root)...)
	case has(SShell) && has(Process) && has(Download):
		x.add(RuleDownloadRun, High, "can download files and run command shells", file, b, via(root)...)
	case has(Download) && has(WriteFile) && has(Dynamic):
		// what it does with the file goes through code whose name the scan cannot read
		x.add(RuleDownloadRun, Medium, "can download files and call code it names at run time", file, b, via(root)...)
	}
	// A hand-made loader (memory-run): native code placed in memory and called through a pointer,
	// with what it maps decrypted, decoded or downloaded first: a program the Mod hides, never a
	// file the game, Windows or antivirus sees (the re-uploads of 2026-12-06: an encrypted
	// resource mapped as a Windows DLL at game start). Memory placed and called by pointer alone
	// is information: MonoMod inside Harmony 2.3+ does it (mprotect and calli) to patch methods.
	if has(MapNative) && has(CallPtr) && has(Decrypt|Base64|Download|LoadBytes) {
		x.add(RuleMemoryRun, High, "can decrypt a program it carries and run it from memory, where it is never a file", file, b, via(root)...)
	}
	if has(SChain) && has(Net|Upload) {
		x.add(RuleChain, Medium, "can look up an address stored on a blockchain: a way to hide where a program downloads from", file, b, via(root)...)
	}
	switch {
	case has(sensitive|Credentials) && has(Upload|SWebhook|STelegramBot):
		x.add(RuleDataTheft, High, "can read where "+where(b)+" keep logins, and can send data", file, b, via(root)...)
	case has(sensitive) && has(Net):
		x.add(RuleDataTheft, Medium, "can read where "+where(b)+" keep logins, and uses the network", file, b, via(root)...)
	}
	if has(SWebhook|STelegramBot) && has(Upload|Net) {
		x.add(RuleExfil, High, "can send data to a "+endpointName(b&(SWebhook|STelegramBot))+": a common way to send stolen data", file, b, via(root)...)
	}
	if has(SAutostart) && has(Process|Registry) {
		x.add(RulePersistence, High, "can make a program start with Windows", file, b, via(root)...)
	}
	if has(SDefender) && has(Process|Registry) {
		x.add(RulePersistence, High, "can change Windows Defender exclusions", file, b, via(root)...)
	}
	if has(Hook) && has(Upload) {
		x.add(RuleInjection, High, "can read the keyboard outside the game and send data", file, b, via(root)...)
	}
}

// settingsRoot: a letter or dialog the Mod's own settings open (a settings window's buttons are
// the player's choice, not a letter that arrives).
func settingsRoot(method string) bool {
	l := strings.ToLower(method)
	return strings.Contains(l, "settings") || strings.Contains(l, "config") || strings.Contains(l, "options")
}

// letter applies the fake-letter rule to one letter or dialog whose buttons open a page or
// start a program. It reports whether one opens a page or starts a program.
func (x *rater) letter(file string, l Root) bool {
	b := l.Bits
	has := func(m Bit) bool { return b&m != 0 }
	if settingsRoot(l.Method) {
		return false
	}
	switch {
	case has(OpenURL|Process) && has(SLure) && (l.Untrusted || has(SPayload|endpoints)):
		x.add(RuleFakeLetter, High, "can show a letter or dialog that sends players to a download", file, b, via(l)...)
	case has(OpenURL|Process) && has(SPayload):
		x.add(RuleFakeLetter, Medium, "can show a letter or dialog whose button opens a link to a program", file, b, via(l)...)
	}
	return has(OpenURL | Process)
}

// netRun: what runs code for the network rule of one DLL (rater.dll). A program started by a
// name the code holds counts only when found by name (DLL.ByName): clean Mods start
// PowerShell or the browser beside an update check (the SecNoisy fixture).
const netRun = LoadBytes | LoadFile | Dynamic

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
	if d.Bits&Inject != 0 {
		x.add(RuleInjection, High, "can write into other programs' memory", file, d.Bits, ev(Inject)...)
	}
	// The network and a way to run code in one DLL, on any call path: code loaded from bytes
	// or files, or called or started by names computed at run time.
	if start := d.Bits&netRun | d.ByName&Process; d.Bits&Net != 0 && start != 0 {
		x.add(RuleDownloadRun, Medium, "uses the network and can load code or start programs it names at run time", file, Net|start, append(ev(Net)[:min(1, len(ev(Net)))], ev(start)...)...)
	}
	// The pieces of a memory-run loader in one DLL on any call path, with a cipher.
	if d.Bits&(MapNative|CallPtr|Decrypt) == MapNative|CallPtr|Decrypt {
		x.add(RuleMemoryRun, Medium, "can decrypt data and place native code in memory to run it", file, MapNative|CallPtr|Decrypt, ev(MapNative|CallPtr|Decrypt)...)
	}
	if d.Incomp != "" {
		x.r.incomplete(file + ": " + d.Incomp)
	}
}

// hidden: the signs that part of a DLL's code is hidden (an obfuscator, calls by name,
// encoded strings). Never a finding on its own: it marks the DLL's findings.
func hidden(d *DLL) []string {
	signs := append([]string(nil), d.Signs...)
	if d.Bits&Dynamic != 0 {
		signs = append(signs, "calls code it names at run time, out of plain sight")
	}
	if d.ByName&(Net|Process|Credentials|Inject) != 0 {
		signs = append(signs, "calls "+strings.Join((d.ByName&(Net|Process|Credentials|Inject)).Names(), ", ")+" by name, out of plain sight")
	}
	return signs
}

// files rates the folder's programs, scripts and shortcuts. Programs, scripts and shortcuts
// are common in Mod folders (tools, build.bat, a shortcut to the game): only a program
// disguised as another file and a script that downloads and runs programs count.
func (x *rater) files() {
	for _, p := range x.r.Programs {
		switch p.Kind {
		case "disguised":
			x.add(RulePrograms, High, "holds a program disguised as another file", p.Rel, 0, fmt.Sprintf("%s is a Windows program named .%s", p.Rel, p.Detail))
		case "script", "shortcut":
			if p.Bits&(Download|Process) == Download|Process || p.Bits&(SDefender|SWebhook|STelegramBot) != 0 {
				x.add(RulePrograms, High, "holds a script or shortcut that downloads and runs programs", p.Rel, p.Bits, p.Rel+": "+p.Detail)
			}
		case "native":
			x.r.incomplete(p.Rel + ": native code: not read")
		}
	}
}

// texts rates the XML texts with links: a letter text that sends players to a download.
func (x *rater) texts(letterOpens bool) {
	for _, t := range x.r.Texts {
		if !t.Letter || t.Bits&(SURL|SPayload) == 0 || t.Bits&SLure == 0 {
			continue
		}
		bad := t.Bits&SPayload != 0 || untrustedText(t.Text)
		if !bad {
			continue
		}
		lv := Medium
		if letterOpens {
			lv = High
		}
		x.add(RuleFakeLetter, lv, "has letter or dialog text that sends players to a download", t.Rel, t.Bits, fmt.Sprintf("%s:%d <%s>: %q", t.Rel, t.Line, t.Tag, clip(t.Text, 120)))
	}
}

// untrustedText: s holds a web address that is not on a trusted host.
func untrustedText(s string) bool {
	for _, u := range reURL.FindAllString(s, -1) {
		if !trustedHost(u) {
			return true
		}
	}
	return false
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
