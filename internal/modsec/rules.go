package modsec

import (
	_ "embed"
	"regexp"
	"strings"
)

// lures.txt holds the invite and lure patterns, in the languages RimWorld players most often
// see them in (they are data, kept out of Go source like other language text).
//
//go:embed lures.txt
var luresTxt string

// lure is the pattern named name in lures.txt ("name: pattern" lines).
func lure(name string) string {
	for _, l := range strings.Split(luresTxt, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), name+": "); ok {
			return v
		}
	}
	panic("lures.txt has no " + name)
}

// Bit is one capability or string class a method has, or reaches through the Mod's own calls.
// Rules combine bits (rate.go); a bit alone is information.
type Bit uint64

// Code capabilities: what the code calls.
const (
	Net         Bit = 1 << iota // System.Net, sockets, UnityWebRequest, WWW
	Upload                      // sends data: UploadData/UploadFile, POST, multipart
	Process                     // starts a program (Process.Start with something that is not a web page or folder)
	OpenURL                     // opens a web page (Application.OpenURL, Process.Start("https://…"))
	OpenFolder                  // opens a folder in the file manager
	LoadBytes                   // loads code from bytes (Assembly.Load(byte[]), AppDomain.Load)
	LoadFile                    // loads a DLL from a path (Assembly.LoadFile/LoadFrom/UnsafeLoadFrom, LoadLibrary)
	Emit                        // generates code (Reflection.Emit)
	Reflect                     // finds members by name (Type.GetType(string), GetMethod(string) …)
	Native                      // calls a native library ([DllImport])
	Inject                      // native calls that write another process's memory or start threads in it
	Hook                        // native keyboard hooks and key state polling
	Registry                    // writes the Windows registry
	Credentials                 // decrypts data protected for the user (DPAPI)
	Letter                      // shows a letter, message box or dialog
	Base64                      // decodes base64 text
	Download                    // fetches bytes or files (DownloadFile, GetByteArrayAsync, DownloadHandler …)
	WriteFile                   // writes a file (File.WriteAllBytes, FileStream …)
	Restart                     // starts the game again (Process.Start of the running program)

	// String classes: what the code's strings say.
	SBrowser   // browser password and cookie stores
	SDiscord   // the Discord client's token store
	SSteam     // Steam's login files
	STelegram  // Telegram Desktop's session
	SWallet    // crypto wallets
	SAutostart // run keys, the Startup folder, scheduled tasks
	SDefender  // Windows Defender exclusions
	SShell     // command shells and system tools used to run scripts
	SWebhook   // Discord webhooks
	STelegramBot
	SPaste    // paste sites
	SFileHost // anonymous file hosts and Discord attachments
	STunnel   // tunnels and dynamic DNS
	SRawIP    // a URL with a numeric address
	SPayload  // a URL of a program or script
	SURL      // any web address
	SInvite   // Discord, QQ group or Telegram invites
	SLure     // download / fix / verify wording
	SObfName  // (assembly level) names that are not readable
)

// stringBits are the string classes (what a method's strings say); the rest is code.
const stringBits = SBrowser | SDiscord | SSteam | STelegram | SWallet | SAutostart | SDefender | SShell | SWebhook |
	STelegramBot | SPaste | SFileHost | STunnel | SRawIP | SPayload | SURL | SInvite | SLure | SObfName

// sensitive: the string classes that name where accounts and passwords are kept.
const sensitive = SBrowser | SDiscord | SSteam | STelegram | SWallet

// endpoints: places stolen data or payloads usually go to or come from.
const endpoints = SWebhook | STelegramBot | SPaste | SFileHost | STunnel | SRawIP

// bitNames are the words the CLI, MCP and the details use for a bit.
var bitNames = map[Bit]string{
	Net: "network", Upload: "sends data", Process: "starts programs", OpenURL: "opens web pages",
	OpenFolder: "opens folders", LoadBytes: "loads code from bytes", LoadFile: "loads DLLs from files",
	Emit: "generates code", Reflect: "finds code by name", Native: "native calls", Inject: "writes other programs' memory",
	Hook: "reads the keyboard outside the game", Registry: "writes the registry", Credentials: "decrypts saved passwords",
	Letter: "shows letters or dialogs", Base64: "decodes base64", Download: "downloads files", WriteFile: "writes files", Restart: "restarts the game",
	SBrowser: "browser password files", SDiscord: "Discord token store", SSteam: "Steam login files",
	STelegram: "Telegram session", SWallet: "crypto wallets", SAutostart: "starts with Windows",
	SDefender: "Defender exclusions", SShell: "command shells", SWebhook: "Discord webhook",
	STelegramBot: "Telegram bot", SPaste: "paste site", SFileHost: "file host", STunnel: "tunnel or dynamic DNS",
	SRawIP: "numeric web address", SPayload: "link to a program", SURL: "web address", SInvite: "invite link",
	SLure: "download or fix wording", SObfName: "unreadable names",
}

// Names lists the words of the bits set in b, in bit order.
func (b Bit) Names() []string {
	var out []string
	for i := 0; i < 64; i++ {
		if x := Bit(1) << i; b&x != 0 {
			if n, ok := bitNames[x]; ok {
				out = append(out, n)
			}
		}
	}
	return out
}

// apiRule maps a called member to a bit. Owner matches the declaring type exactly, or as a
// namespace prefix when it ends in "."; Name "" matches every member.
type apiRule struct {
	owner, name string
	bit         Bit
}

// apiRules: the members that give code capabilities. Process.Start is classified by its
// argument (dll.go), not here.
var apiRules = []apiRule{
	// System.Net types that only parse or name things
	{"System.Net.WebUtility", "", 0}, {"System.Net.IPAddress", "", 0}, {"System.Net.IPEndPoint", "", 0},
	{"System.Net.HttpStatusCode", "", 0}, {"System.Net.WebHeaderCollection", "", 0}, {"System.Net.HttpUtility", "", 0},
	{"System.Net.WebClient", "DownloadFile", Download | WriteFile | Net},
	{"System.Net.WebClient", "Download", Download | Net},
	{"System.Net.WebClient", "OpenRead", Download | Net},
	{"System.Net.Http.HttpClient", "GetByteArray", Download | Net},
	{"System.Net.Http.HttpClient", "GetStream", Download | Net},
	{"System.Net.Http.HttpContent", "ReadAsByteArray", Download | Net},
	{"System.Net.Http.HttpContent", "ReadAsStream", Download | Net},
	{"System.Net.Http.HttpContent", "CopyTo", Download | Net},
	{"System.Net.WebResponse", "GetResponseStream", Download | Net},
	{"System.Net.HttpWebResponse", "GetResponseStream", Download | Net},
	{"UnityEngine.Networking.DownloadHandlerFile", "", Download | WriteFile | Net},
	{"UnityEngine.Networking.DownloadHandler", "get_data", Download | Net},
	{"UnityEngine.WWW", "get_bytes", Download | Net},
	{"System.IO.File", "WriteAllBytes", WriteFile}, {"System.IO.File", "Create", WriteFile}, {"System.IO.File", "OpenWrite", WriteFile},
	{"System.IO.File", "WriteAllText", WriteFile}, {"System.IO.File", "WriteAllLines", WriteFile}, {"System.IO.File", "Copy", WriteFile},
	{"System.IO.FileStream", ".ctor", WriteFile},
	{"System.Net.WebClient", "Upload", Upload}, // prefix of UploadData, UploadFile …
	{"System.Net.Http.HttpClient", "Post", Upload},
	{"System.Net.Http.HttpClient", "Put", Upload},
	{"System.Net.Http.MultipartFormDataContent", "", Upload},
	{"UnityEngine.Networking.UnityWebRequest", "Post", Upload},
	{"UnityEngine.Networking.UnityWebRequest", "Put", Upload},
	{"UnityEngine.WWWForm", "", Upload},
	{"System.Net.", "", Net},
	{"UnityEngine.Networking.UnityWebRequest", "", Net},
	{"UnityEngine.Networking.UnityWebRequestAssetBundle", "", Net},
	{"UnityEngine.Networking.UnityWebRequestTexture", "", Net},
	{"UnityEngine.WWW", "", Net},
	{"UnityEngine.Application", "OpenURL", OpenURL},
	{"System.Reflection.Assembly", "Load", LoadBytes}, // Load(byte[]) — Load(string) is LoadFile below
	{"System.AppDomain", "Load", LoadBytes},
	{"System.Reflection.Assembly", "LoadFile", LoadFile},
	{"System.Reflection.Assembly", "LoadFrom", LoadFile},
	{"System.Reflection.Assembly", "UnsafeLoadFrom", LoadFile},
	{"System.Reflection.Emit.", "", Emit},
	{"System.Type", "GetType", Reflect},
	{"System.Reflection.Assembly", "GetType", Reflect},
	{"System.Type", "InvokeMember", Reflect},
	{"System.Activator", "CreateInstance", Reflect},
	{"Microsoft.Win32.RegistryKey", "SetValue", Registry},
	{"Microsoft.Win32.RegistryKey", "CreateSubKey", Registry},
	{"Microsoft.Win32.Registry", "SetValue", Registry},
	{"System.Security.Cryptography.ProtectedData", "Unprotect", Credentials},
	{"System.Convert", "FromBase64String", Base64},
	{"Verse.LetterStack", "ReceiveLetter", Letter},
	{"Verse.LetterMaker", "MakeLetter", Letter},
	{"Verse.Dialog_MessageBox", "", Letter},
	{"Verse.Find", "get_LetterStack", Letter},
	{"Verse.Dialog_NodeTree", "", Letter},
	{"RimWorld.Dialog_NodeTree", "", Letter},
	{"Verse.DiaOption", ".ctor", Letter},
	{"Verse.ChoiceLetter", "", Letter},
}

// nativeRule maps a native entry point (case-insensitive prefix) to a bit.
var nativeRules = []struct {
	name string
	bit  Bit
}{
	{"WriteProcessMemory", Inject}, {"CreateRemoteThread", Inject}, {"VirtualAllocEx", Inject},
	{"NtWriteVirtualMemory", Inject}, {"NtUnmapViewOfSection", Inject}, {"ZwUnmapViewOfSection", Inject},
	{"QueueUserAPC", Inject}, {"SetThreadContext", Inject}, {"NtCreateThreadEx", Inject}, {"RtlCreateUserThread", Inject},
	{"SetWindowsHookEx", Hook}, {"GetAsyncKeyState", Hook}, {"GetKeyboardState", Hook},
	{"URLDownloadToFile", Net | Download | WriteFile}, {"InternetOpen", Net}, {"InternetReadFile", Net}, {"WinHttp", Net},
	{"ShellExecute", Process}, {"WinExec", Process}, {"CreateProcess", Process},
	{"LoadLibrary", LoadFile},
	{"CryptUnprotectData", Credentials},
	{"RegSetValue", Registry}, {"RegCreateKey", Registry},
}

// strRule finds a string class in a string (lower-cased, with \ and / both kept).
type strRule struct {
	sub string // a lower-case substring
	bit Bit
}

var strRules = []strRule{
	{"login data", SBrowser}, {"\\user data\\", SBrowser}, {"local state", SBrowser}, {"web data", SBrowser},
	{"\\network\\cookies", SBrowser}, {"cookies.sqlite", SBrowser}, {"logins.json", SBrowser}, {"key4.db", SBrowser},
	{"google\\chrome", SBrowser}, {"firefox\\profiles", SBrowser}, {"bravesoftware", SBrowser}, {"opera software", SBrowser},
	{"edge\\user data", SBrowser},
	{"local storage\\leveldb", SDiscord}, {"discordcanary", SDiscord}, {"discordptb", SDiscord}, {"dqw4w9wgxcq:", SDiscord},
	{"ssfn", SSteam}, {"loginusers.vdf", SSteam}, {"steam\\config", SSteam}, {"config.vdf", SSteam},
	{"tdata", STelegram}, {"telegram desktop", STelegram},
	{"wallet.dat", SWallet}, {"\\exodus", SWallet}, {"\\electrum", SWallet}, {"nkbihfbeogaeaoehlefnkodbefgpgknn", SWallet},
	{"ethereum\\keystore", SWallet}, {"atomic\\local storage", SWallet},
	{"currentversion\\run", SAutostart}, {"start menu\\programs\\startup", SAutostart}, {"schtasks", SAutostart},
	{"add-mppreference", SDefender}, {"set-mppreference", SDefender}, {"exclusionpath", SDefender},
	{"disablerealtimemonitoring", SDefender}, {"windows defender\\exclusions", SDefender},
	{"cmd.exe", SShell}, {"powershell", SShell}, {"-encodedcommand", SShell}, {"mshta", SShell}, {"rundll32", SShell},
	{"regsvr32", SShell}, {"certutil", SShell}, {"bitsadmin", SShell}, {"wscript", SShell}, {"cscript", SShell},
	{"-windowstyle hidden", SShell},
	{"discord.com/api/webhooks", SWebhook}, {"discordapp.com/api/webhooks", SWebhook},
	{"api.telegram.org/bot", STelegramBot},
	{"pastebin.com/raw", SPaste}, {"paste.ee/r/", SPaste}, {"hastebin", SPaste}, {"rentry.co", SPaste}, {"pastes.io", SPaste},
	{"cdn.discordapp.com/attachments", SFileHost}, {"media.discordapp.net/attachments", SFileHost}, {"transfer.sh", SFileHost},
	{"anonfiles", SFileHost}, {"gofile.io", SFileHost}, {"catbox.moe", SFileHost}, {"temp.sh", SFileHost}, {"0x0.st", SFileHost},
	{"file.io/", SFileHost},
	{"ngrok.io", STunnel}, {"ngrok-free.app", STunnel}, {"trycloudflare.com", STunnel}, {"duckdns.org", STunnel}, {"ddns.net", STunnel},
	{"discord.gg/", SInvite}, {"discord.com/invite", SInvite}, {"discordapp.com/invite", SInvite}, {"qm.qq.com", SInvite},
	{"jq.qq.com", SInvite}, {"t.me/", SInvite},
}

var (
	reURL     = regexp.MustCompile(`(?i)\bhttps?://[^\s"'<>]+`)
	reRawIP   = regexp.MustCompile(`(?i)\bhttps?://(\d{1,3})\.(\d{1,3})\.\d{1,3}\.\d{1,3}`)
	rePayload = regexp.MustCompile(`(?i)\bhttps?://[^/\s"'<>]+/[^\s"'<>?#]*\.(exe|scr|bat|cmd|ps1|vbs|msi|hta|jar|pif)(?:$|[?#\s"'<>])`)
	reQQ      = regexp.MustCompile(lure("qq"))
	// lure wording, in the languages RimWorld players most often see it in
	reLure = regexp.MustCompile(lure("lure"))
)

// classify returns the string classes of one string.
func classify(s string) Bit {
	if len(s) < 4 {
		return 0
	}
	l := strings.ToLower(s)
	var b Bit
	for _, r := range strRules {
		if strings.Contains(l, r.sub) {
			b |= r.bit
		}
	}
	// "tdata" and "ssfn" are short: only as path parts
	if b&STelegram != 0 && !strings.Contains(l, "telegram") && !pathPart(l, "tdata") {
		b &^= STelegram
	}
	if b&SSteam != 0 && strings.Contains(l, "ssfn") && !strings.Contains(l, "vdf") && !strings.Contains(l, "steam") && !pathPart(l, "ssfn") {
		b &^= SSteam
	}
	if strings.Contains(l, "://") {
		if reURL.MatchString(s) {
			b |= SURL
		}
		if m := reRawIP.FindStringSubmatch(s); m != nil && !localIP(m[1], m[2]) {
			b |= SRawIP
		}
		if rePayload.MatchString(s) {
			b |= SPayload
		}
	}
	if reQQ.MatchString(s) {
		b |= SInvite
	}
	if reLure.MatchString(s) {
		b |= SLure
	}
	return b
}

// pathPart: name is a whole segment of a path in l ("\tdata\", "/tdata").
func pathPart(l, name string) bool {
	for i := 0; ; {
		j := strings.Index(l[i:], name)
		if j < 0 {
			return false
		}
		j += i
		before := j == 0 || l[j-1] == '\\' || l[j-1] == '/'
		end := j + len(name)
		after := end == len(l) || l[end] == '\\' || l[end] == '/' || l[end] == '*' || l[end] == '.'
		if before && after && (j > 0 || end < len(l)) {
			return true
		}
		i = j + 1
	}
}

func localIP(a, b string) bool {
	return a == "127" || a == "10" || a == "0" || a == "192" && b == "168" || a == "172" && b >= "16" && b <= "31"
}

// trustedHost: pages a Mod's own letter may point players to without that being a lure on
// its own (its Workshop page, its repository, the game's wiki). Download paths on them are
// not trusted: anyone can upload a release.
func trustedHost(u string) bool {
	l := strings.ToLower(u)
	l = strings.TrimPrefix(strings.TrimPrefix(l, "https://"), "http://")
	l = strings.TrimPrefix(l, "www.")
	for _, bad := range []string{"/releases/download/", "/raw/", "raw.githubusercontent", "/-/raw/", "/archive/", "/blob/"} {
		if strings.Contains(l, bad) {
			return false
		}
	}
	for _, h := range []string{"steamcommunity.com/", "store.steampowered.com/", "github.com/", "gitlab.com/", "ludeon.com/", "rimworldwiki.com/", "rimworldgame.com/", "steam://"} {
		if strings.HasPrefix(l, h) {
			return true
		}
	}
	return false
}

// obfuscatorMarkers are attribute and type names that obfuscators leave in their output.
var obfuscatorMarkers = []string{
	"ConfusedByAttribute", "DotfuscatorAttribute", "ObfuscatedByGoliath", "BabelObfuscatorAttribute",
	"SmartAssembly.Attributes", "PoweredByAttribute", "CryptoObfuscator", "Xenocode", "NETReactor",
	"YanoAttribute", "Beds-Protector", "AgileDotNet", "EazfuscatorNet", "ObfuscatedByAgileDotNet",
}
