package modsec

import (
	_ "embed"
	"strings"
)

// strings.dat is strings.txt encoded (encodeStrings): the paths, markers and API names the scan
// looks for are the ones account stealers carry, and antivirus heuristics that find them
// together in a program call it a stealer. The program carries them encoded and decodes them
// when the package loads. Edit strings.txt; `go test ./internal/modsec -run TestStringsDat
// -update` writes strings.dat, and the test fails while the two differ.
//
//go:embed strings.dat
var stringsDat []byte

// stringsKey: not a secret, only enough to keep the text out of the program file.
const stringsKey = "RimArcho Mod security scan"

// encodeStrings turns text into strings.dat and back (the same operation both ways).
func encodeStrings(b []byte) []byte {
	out := make([]byte, len(b))
	for i, c := range b {
		out[i] = c ^ stringsKey[i%len(stringsKey)] ^ byte(i*7)
	}
	return out
}

// classNames are the words strings.txt uses for bits.
var classNames = map[string]Bit{
	"browser": SBrowser, "discord": SDiscord, "steam": SSteam, "telegram": STelegram, "wallet": SWallet,
	"autostart": SAutostart, "defender": SDefender, "shell": SShell, "webhook": SWebhook, "telegrambot": STelegramBot,
	"paste": SPaste, "filehost": SFileHost, "tunnel": STunnel, "invite": SInvite, "chain": SChain,
	"inject": Inject, "hook": Hook, "net": Net, "download": Download, "writefile": WriteFile, "process": Process,
	"loadfile": LoadFile, "credentials": Credentials, "registry": Registry, "upload": Upload, "mapnative": MapNative,
}

// nameRule is a name and the bits it gives.
type nameRule struct {
	name string
	bit  Bit
}

// The decoded tables: strRules (a lower-case substring of a string), nativeRules (a native
// entry point, case-insensitive prefix) and reflected (a whole string naming a capable API,
// counted when the DLL uses reflection), patterns (regular expressions by name) and
// obfuscatorMarkers (attribute and type names that obfuscators leave in their output).
var strRules, nativeRules, reflected, patterns, obfuscatorMarkers = loadStrings(encodeStrings(stringsDat))

func loadStrings(text []byte) (str, native []nameRule, refl map[string]Bit, pats map[string]string, marks []string) {
	refl, pats = map[string]Bit{}, map[string]string{}
	for _, l := range strings.Split(string(text), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.SplitN(l, "\t", 3)
		if len(f) != 3 {
			panic("modsec strings: bad line " + l)
		}
		switch f[0] {
		case "pattern":
			pats[f[1]] = f[2]
			continue
		case "marker":
			marks = append(marks, f[2])
			continue
		}
		var b Bit
		for _, n := range strings.Split(f[1], "|") {
			x, ok := classNames[n]
			if !ok {
				panic("modsec strings: unknown class " + n)
			}
			b |= x
		}
		switch f[0] {
		case "str":
			str = append(str, nameRule{f[2], b})
		case "native":
			native = append(native, nameRule{f[2], b})
		case "reflect":
			refl[f[2]] = b
		default:
			panic("modsec strings: unknown section " + f[0])
		}
	}
	return str, native, refl, pats, marks
}
