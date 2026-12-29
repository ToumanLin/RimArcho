package workshoppublish_test

import (
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/ToumanLin/RimArcho/internal/workshoppublish"
)

func utf16le(s string) string {
	var b strings.Builder
	for _, u := range utf16.Encode([]rune(s)) {
		b.WriteByte(byte(u))
		b.WriteByte(byte(u >> 8))
	}
	return b.String()
}

// TestRule13PublishNamesPrivateContent (13 §4.4): the preview warns about keys and about paths
// with the author's user name in what is uploaded, in a DLL's code and debug path too. It
// names the files, never the key or the name, and refuses nothing. Examples, build servers,
// files that are left out and web addresses do not count.
func TestRule13PublishNamesPrivateContent(t *testing.T) {
	letters := "aB3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zA5bC7d" // synthetic; joined at run time so no scanner takes it for real
	github, ai := "gh"+"p_"+letters[:36], "s"+"k-proj-"+letters+letters[:8]
	m, err := workshoppublish.ReadMod(modFixture(t, map[string]string{
		// across the search's 1 MiB window, one byte off UTF-16's alignment
		"1.6/Assemblies/Beds.dll":   strings.Repeat("\x01", 1<<20-41) + utf16le("token="+github) + "\x00\x00RSDS\x00D:\\x\x00C:\\Users\\Mei Lin\\src\\Beds\\obj\\Release\\Beds.pdb\x00",
		"1.7/Assemblies/Beds.dll":   "\x00C:\\Users\\Mei Lin\\src\\Beds\\obj\\Release\\Beds.pdb\x00",
		"Defs/Ai.xml":               "<Defs><key>" + ai + "</key></Defs>",
		"Source/notes.txt":          "run /home/mei/build.sh",
		"Source/server.json":        `{"p":"C:\\Users\\mei\\x"}`,
		"Source/deploy.txt":         "-----BEGIN OPENSSH PRIVATE KEY-----\n",
		"Fine/a.txt":                "ghp_" + strings.Repeat("x", 36) + ` C:\Users\Public\x C:\Users\<name>\x C:\Users\%USERNAME%\x D:\a\_work\x /home/runner/x https://example.com/home/mei/x`,
		"Fine/b.txt":                "a task-" + letters + " and Textures/home/mei/x",
		"Source/obj/left-out.txt":   github,
		"Textures/not-searched.png": `C:\Users\mei\x`,
	}), "", workshoppublish.ModOptions{})
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(m.Warnings, "\n")
	for _, want := range []string{
		"1.6/Assemblies/Beds.dll: what looks like a GitHub token",
		"Defs/Ai.xml: what looks like an API key of an AI service",
		"Source/deploy.txt: what looks like a private key",
		`1.6/Assemblies/Beds.dll, 1.7/Assemblies/Beds.dll, Source/server.json: a path with a computer's user name (C:\Users\…\src\Beds\obj\Release\Beds.pdb)`,
		"Source/notes.txt: a path with a computer's user name (/home/…/build.sh)",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no warning %q in:\n%s", want, all)
		}
	}
	if len(m.Warnings) != 5 {
		t.Errorf("%d warnings, want 5:\n%s", len(m.Warnings), all)
	}
	for _, secret := range []string{letters[:12], "Mei Lin", "mei"} {
		if strings.Contains(all, secret) {
			t.Errorf("the warnings repeat %q", secret)
		}
	}
}
