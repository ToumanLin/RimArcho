package cmds_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// publishKit is a synthetic Mod and a fake Steam worker that records what it was sent.
type publishKit struct {
	*testkit.Env
	mod   string
	calls []steamworks.PublishRequest
	files []map[string]string // the uploaded files of each call
	lines []string            // what the worker answers
	err   error
	seen  func() // runs inside the worker
}

func newPublishKit(t *testing.T) *publishKit {
	k := &publishKit{Env: testkit.New(t)}
	k.mod = filepath.Join(k.Root, "my mods", "Beds")
	k.AddEnv(false)
	k.WriteFile(filepath.Join(k.Game, steamworks.LibName), "fixture DLL")
	k.WriteFile(filepath.Join(k.mod, "About", "About.xml"), "<ModMetaData><name>Synthetic Beds</name><packageId>test.beds</packageId><description>From About &lt;b&gt;</description><supportedVersions><li>1.6</li></supportedVersions></ModMetaData>")
	k.WriteFile(filepath.Join(k.mod, "Defs", "Beds.xml"), "<Defs/>")
	k.App.SteamWorkerStream = func(_ context.Context, _ string, args []string, line func(string)) error {
		if len(args) != 2 || args[0] != steamworks.Publish {
			t.Fatalf("worker args %q", args)
		}
		r, err := steamworks.ReadPublishRequest(args[1])
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		if err := filepath.WalkDir(r.Content, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(r.Content, p)
			b, err := os.ReadFile(p)
			got[filepath.ToSlash(rel)] = string(b)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if r.Preview != "" {
			b, err := os.ReadFile(r.Preview)
			if err != nil {
				t.Fatal(err)
			}
			got["<image>"] = string(b)
		}
		k.calls, k.files = append(k.calls, r), append(k.files, got)
		if k.seen != nil {
			k.seen()
		}
		for _, l := range k.lines {
			line(l)
		}
		return k.err
	}
	return k
}

func (k *publishKit) run(args ...string) (string, int) {
	return cmds.Execute(k.App, append([]string{"workshop", "publish", k.mod}, args...))
}

var publishTokenRe = regexp.MustCompile(`(?m)^  token: ([0-9a-f]{32})$`)

func (k *publishKit) token(args ...string) string {
	k.T.Helper()
	out, code := k.run(args...)
	m := publishTokenRe.FindStringSubmatch(out)
	if code != cmds.ExitOK || m == nil {
		k.T.Fatalf("preview %q (%d):\n%s", args, code, out)
	}
	return m[1]
}

// publish previews and confirms.
func (k *publishKit) publish(args ...string) (string, int) {
	k.T.Helper()
	return k.run(append(args, "--yes", "--token", k.token(args...))...)
}

func (k *publishKit) idFile() string { return filepath.Join(k.mod, "About", "PublishedFileId.txt") }

func (k *publishKit) last() (steamworks.PublishRequest, map[string]string) {
	k.T.Helper()
	if len(k.calls) == 0 {
		k.T.Fatal("the worker was not started")
	}
	return k.calls[len(k.calls)-1], k.files[len(k.files)-1]
}

func published(id uint64) []string {
	return []string{fmt.Sprintf("PUBLISHED %d 0", id), steamworks.DoneLine(steamworks.Publish, 1)}
}

func created(id uint64) []string {
	return append([]string{fmt.Sprintf("CREATED %d 1", id)}, published(id)...)
}

func wantText(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("no %q in:\n%s", w, out)
		}
	}
}

// A first publish is private with About.xml's description; the ID lands in the Mod, the
// copies are gone, and the next publish is an update that keeps both.
func TestPublishFirstThenUpdate(t *testing.T) {
	t.Parallel()
	k := newPublishKit(t)
	out, _ := k.run("--new-item")
	wantText(t, out, "nothing was sent and Steam was not contacted", "would create a new RimWorld Workshop item", "visibility: set to private",
		"description: set to 14 bytes", "From About <b>", "tags: all set to Mod, 1.6", "Defs/Beds.xml  7 B", "--yes --token")
	if _, err := os.Stat(k.idFile()); !os.IsNotExist(err) {
		t.Fatal("a preview wrote the ID file")
	}
	k.lines = created(4242)
	out, code := k.publish("--new-item")
	if code != cmds.ExitOK {
		t.Fatalf("%s", out)
	}
	wantText(t, out, "ws:4242 Synthetic Beds published", "visibility: private", "legal agreement", "id file: saved")
	r, files := k.last()
	if r.ID != 0 || r.Visibility == nil || *r.Visibility != 2 || r.Description != "From About <b>" || r.Title != "Synthetic Beds" {
		t.Fatalf("first request %+v", r)
	}
	if files["Defs/Beds.xml"] != "<Defs/>" || files["About/PublishedFileId.txt"] != "" {
		t.Fatalf("first upload %q", files)
	}
	if _, err := os.Stat(filepath.Dir(r.Content)); !os.IsNotExist(err) {
		t.Error("the staging folder is still there")
	}
	if b, _ := os.ReadFile(k.idFile()); string(b) != "4242\n" {
		t.Fatalf("ID file %q", b)
	}
	if out, code := k.run("--new-item"); code != cmds.ExitError || !strings.Contains(out, "already has a Workshop item") {
		t.Fatalf("--new-item again (%d): %s", code, out)
	}

	k.lines = published(4242)
	out, _ = k.run("--note", "Fixes")
	wantText(t, out, "would update ws:4242", "visibility: kept", "description: kept", "image: kept", "title: replaced by Synthetic Beds", "Fixes")
	if out, code := k.publish("--note", "Fixes"); code != cmds.ExitOK {
		t.Fatal(out)
	}
	r, files = k.last()
	if r.ID != 4242 || r.Visibility != nil || r.Description != "" || r.Note != "Fixes" || r.Preview != "" || files["About/PublishedFileId.txt"] != "4242\n" {
		t.Fatalf("update %+v %q", r, files)
	}
}

// What the player gives wins over the defaults, on both kinds of publish.
func TestPublishGivenFields(t *testing.T) {
	t.Parallel()
	k := newPublishKit(t)
	text, zh, ko, image := filepath.Join(k.Root, "page.txt"), filepath.Join(k.Root, "zh.txt"), filepath.Join(k.Root, "ko.txt"), filepath.Join(k.Root, "page.GIF")
	k.WriteFile(text, "[h1]Beds[/h1]\n\narcho scan #abcd stays\n")
	k.WriteFile(zh, "[h1]zh[/h1]")
	k.WriteFile(ko, "[h1]ko[/h1]")
	k.WriteFile(image, "gif bytes")
	k.WriteFile(k.idFile(), "4242")
	args := []string{"--visibility", "unlisted", "--description", text, "--description-zh", zh, "--description-ko", ko, "--preview", image, "--exclude", "Defs"}
	out, _ := k.run(args...)
	wantText(t, out, "visibility: replaced by unlisted", "schinese", "koreana", "page.GIF (9 B)", "Defs  excluded")
	// The full text is shown as Steam gets it: nothing is rewritten as a command.
	part, code := k.run(append(args, "--show", "description")...)
	if code != cmds.ExitOK || !strings.Contains(part, "[h1]Beds[/h1]\n\narcho scan #abcd stays\n") {
		t.Fatalf("--show description (%d):\n%s", code, part)
	}
	// Each language's --show prints that language's text only.
	if part, _ := k.run(append(args, "--show", "description-ko")...); !strings.Contains(part, "[h1]ko[/h1]") || strings.Contains(part, "[h1]zh[/h1]") {
		t.Fatalf("--show description-ko:\n%s", part)
	}
	k.lines = published(4242)
	if out, code := k.publish(args...); code != cmds.ExitOK {
		t.Fatal(out)
	}
	r, files := k.last()
	if *r.Visibility != 3 || !strings.HasPrefix(r.Description, "[h1]Beds") || len(r.Translations) != 2 || r.Translations[0].Language != "schinese" || r.Translations[1].Language != "koreana" || files["<image>"] != "gif bytes" || files["Defs/Beds.xml"] != "" || files["page.GIF"] != "" {
		t.Fatalf("%+v %q", r, files)
	}
}

// Every change after the preview, and every other field, is refused before Steam.
func TestPublishTokenMismatch(t *testing.T) {
	t.Parallel()
	k := newPublishKit(t)
	k.WriteFile(k.idFile(), "4242")
	image, text := filepath.Join(k.Root, "page.png"), filepath.Join(k.Root, "page.txt")
	k.WriteFile(image, "one")
	k.WriteFile(text, "one")
	k.lines = published(4242)
	base := []string{"--note", "n", "--preview", image, "--description", text}
	about, err := os.ReadFile(filepath.Join(k.mod, "About", "About.xml"))
	if err != nil {
		t.Fatal(err)
	}
	edit := func(path, text string) func() { return func() { k.WriteFile(path, text) } }
	defs := filepath.Join(k.mod, "Defs", "Beds.xml")
	for name, tc := range map[string]struct {
		change, undo func()
		args         []string
	}{
		"a file's content, same size": {edit(defs, "<defs/>"), edit(defs, "<Defs/>"), base},
		"a new file":                  {edit(filepath.Join(k.mod, "new.txt"), "x"), func() { os.Remove(filepath.Join(k.mod, "new.txt")) }, base},
		"the title":                   {edit(filepath.Join(k.mod, "About", "About.xml"), strings.Replace(string(about), "Beds<", "Bods<", 1)), edit(filepath.Join(k.mod, "About", "About.xml"), string(about)), base},
		"the item":                    {edit(k.idFile(), "4243"), edit(k.idFile(), "4242"), base},
		"the image":                   {edit(image, "two"), edit(image, "one"), base},
		"the description":             {edit(text, "two"), edit(text, "one"), base},
		"another note":                {nil, nil, append([]string{"--note", "m"}, base[2:]...)},
		"a visibility":                {nil, nil, append([]string{"--visibility", "public"}, base...)},
		"another item":                {nil, nil, append([]string{"--item", "5"}, base...)},
		"an exclude":                  {nil, nil, append([]string{"--exclude", "Defs"}, base...)},
		"a translation":               {nil, nil, append([]string{"--description-zh", text}, base...)},
		"a Korean translation":        {nil, nil, append([]string{"--description-ko", text}, base...)},
		"no description":              {nil, nil, base[:4]},
	} {
		token := k.token(base...)
		if tc.change != nil {
			tc.change()
		}
		out, code := k.run(append(tc.args[:len(tc.args):len(tc.args)], "--yes", "--token", token)...)
		if code != cmds.ExitError || !strings.Contains(out, "Steam was not contacted") {
			t.Errorf("%s (%d): %s", name, code, out)
		}
		if tc.undo != nil {
			tc.undo()
		}
	}
	token := k.token(base...)
	for _, args := range [][]string{{"--yes"}, {"--yes", "--token", ""}, {"--yes", "--token", token, "--show", "files"}} {
		if out, code := k.run(append(base[:len(base):len(base)], args...)...); code != cmds.ExitUsage {
			t.Errorf("%q (%d): %s", args, code, out)
		}
	}
	for _, args := range [][]string{{"--yes", "--token", "0"}, {"--yes", "--token", strings.Repeat("0", 32)}} {
		if out, code := k.run(append(base[:len(base):len(base)], args...)...); code != cmds.ExitError {
			t.Errorf("%q (%d): %s", args, code, out)
		}
	}
	if out, code := k.run(append(base[:len(base):len(base)], "--yes", "--token", token, "--dry-run")...); code != cmds.ExitOK || !strings.HasPrefix(out, "preview of") {
		t.Errorf("--dry-run with --yes (%d): %s", code, out)
	}
	if len(k.calls) != 0 {
		t.Fatalf("Steam was contacted: %+v", k.calls)
	}
	// Undone changes match again, so the refusals above were about the changes.
	if out, code := k.run(append(base[:len(base):len(base)], "--yes", "--token", token)...); code != cmds.ExitOK || len(k.calls) != 1 {
		t.Fatalf("the unchanged publish (%d): %s", code, out)
	}
}

// A change made while Steam reads does not reach the upload: it reads the copies.
func TestPublishUploadsTheCopies(t *testing.T) {
	t.Parallel()
	k := newPublishKit(t)
	k.WriteFile(k.idFile(), "4242")
	k.lines = published(4242)
	k.seen = func() {
		r, _ := k.last()
		k.WriteFile(filepath.Join(k.mod, "Defs", "Beds.xml"), "changed")
		if b, _ := os.ReadFile(filepath.Join(r.Content, "Defs", "Beds.xml")); string(b) != "<Defs/>" {
			t.Errorf("the upload changed: %q", b)
		}
	}
	if out, code := k.publish(); code != cmds.ExitOK {
		t.Fatal(out)
	}
}

// Steam created the item and then failed: the retry finishes that item, with the first
// publish's defaults, and cannot create another.
func TestPublishPartialFailureThenRetry(t *testing.T) {
	t.Parallel()
	for _, idLost := range []bool{false, true} {
		k := newPublishKit(t)
		k.lines = []string{"CREATED 4242 0", steamworks.ErrorLine("Steam rejected SetItemContent")}
		if idLost {
			// The ID file becomes unwritable after the check before CreateItem.
			k.seen = func() {
				os.Remove(k.idFile())
				k.MkdirAll(k.idFile())
			}
		}
		first := k.token("--new-item")
		out, code := k.run("--new-item", "--yes", "--token", first)
		if code != cmds.ExitError {
			t.Fatalf("idLost %v (%d): %s", idLost, code, out)
		}
		wantText(t, out, "SetItemContent", "id=4242")
		if idLost {
			wantText(t, out, "could not be saved", "--item 4242")
			os.Remove(k.idFile())
		}
		k.seen = nil
		if out, code := k.run("--new-item", "--yes", "--token", first); code != cmds.ExitError || len(k.calls) != 1 || !strings.Contains(out, "4242") {
			t.Fatalf("idLost %v: the same call again (%d, %d calls): %s", idLost, code, len(k.calls), out)
		}
		out, _ = k.run()
		wantText(t, out, "would finish the first publish of ws:4242", "visibility: set to private", "From About")
		k.lines = published(4242)
		if out, code := k.publish(); code != cmds.ExitOK {
			t.Fatal(out)
		}
		if r, _ := k.last(); r.ID != 4242 || r.Visibility == nil || *r.Visibility != 2 || r.Description == "" {
			t.Fatalf("retry %+v", r)
		}
		if b, _ := os.ReadFile(k.idFile()); strings.TrimSpace(string(b)) != "4242" {
			t.Fatalf("ID file %q", b)
		}
		out, _ = k.run()
		wantText(t, out, "would update ws:4242", "visibility: kept", "description: kept")
	}
}

// The main update went up and only a translation failed: the next publish is an update.
func TestPublishTranslationFails(t *testing.T) {
	t.Parallel()
	k := newPublishKit(t)
	zh := filepath.Join(k.Root, "zh.txt")
	k.WriteFile(zh, "zh")
	k.lines = []string{"CREATED 4242 0", "PUBLISHED 4242 0", steamworks.ErrorLine("schinese translation: no")}
	if out, code := k.publish("--new-item", "--description-zh", zh); code != cmds.ExitError || !strings.Contains(out, "translation") {
		t.Fatalf("(%d) %s", code, out)
	}
	out, _ := k.run()
	wantText(t, out, "would update ws:4242", "visibility: kept")
}

// Nothing was created: no ID file stays behind, and a worker that died says what to check.
func TestPublishNothingCreated(t *testing.T) {
	t.Parallel()
	k := newPublishKit(t)
	k.lines = []string{steamworks.ErrorLine("Steam must be running and signed in before publishing")}
	out, code := k.publish("--new-item")
	if code != cmds.ExitError || strings.Contains(out, "empty item") {
		t.Fatalf("(%d) %s", code, out)
	}
	k.lines, k.err = nil, errors.New("exit status 2")
	out, code = k.publish("--new-item")
	if code != cmds.ExitError || !strings.Contains(out, "empty item") {
		t.Fatalf("(%d) %s", code, out)
	}
	if _, err := os.Stat(k.idFile()); !os.IsNotExist(err) {
		t.Fatal("an empty ID file stayed")
	}
	// An ID that could not be saved is found out before Steam is contacted.
	calls := len(k.calls)
	k.WriteFile(k.idFile(), "")
	if err := os.Chmod(k.idFile(), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(k.idFile(), 0o644) })
	if f, err := os.OpenFile(k.idFile(), os.O_WRONLY, 0); err == nil {
		f.Close() // root ignores the mode
	} else if out, code := k.publish("--new-item"); code != cmds.ExitError || len(k.calls) != calls || !strings.Contains(out, "nothing was sent") {
		t.Fatalf("read-only ID file (%d): %s", code, out)
	}
}

func TestPublishRefusesTheseMods(t *testing.T) {
	t.Parallel()
	k := newPublishKit(t)
	k.WriteFile(k.idFile(), "3844969469")
	if out, code := k.run(); code != cmds.ExitError || !strings.Contains(out, "archo monitor publish") {
		t.Errorf("Archo Monitor's item (%d): %s", code, out)
	}
	os.Remove(k.idFile())
	about, _ := os.ReadFile(filepath.Join(k.mod, "About", "About.xml"))
	k.WriteFile(filepath.Join(k.mod, "About", "About.xml"), strings.Replace(string(about), "From About", strings.Repeat("x", 8001), 1))
	if out, code := k.run("--new-item"); code != cmds.ExitError || !strings.Contains(out, "--description") {
		t.Errorf("a long About.xml description (%d): %s", code, out)
	}
	k.mod = filepath.Join(k.Workshop, "5001")
	k.WriteFile(filepath.Join(k.mod, "About", "About.xml"), string(about))
	if out, code := k.run("--new-item"); code != cmds.ExitError || !strings.Contains(out, "Steam's copy") {
		t.Errorf("a first publish from a Workshop folder (%d): %s", code, out)
	}
	if out, code := k.run("--note", "bad\xffutf8", "--item", "5"); code != cmds.ExitError || !strings.Contains(out, "UTF-8") {
		t.Errorf("a note that is not UTF-8 (%d): %s", code, out)
	}
}

// A folder needs no store or Game Config; a reference does.
func TestPublishFolderAndReference(t *testing.T) {
	k := newPublishKit(t)
	k.WriteFile(k.idFile(), "4242")
	bare := &app.App{Home: filepath.Join(t.TempDir(), "absent")}
	out, code := cmds.Execute(bare, []string{"workshop", "publish", k.mod, "--dry-run"})
	if code != cmds.ExitOK || !strings.HasPrefix(out, "preview of publishing Synthetic Beds") {
		t.Fatalf("(%d) %s", code, out)
	}
	if _, err := os.Stat(bare.Home); !os.IsNotExist(err) {
		t.Fatal("a preview made the data folder")
	}
	t.Chdir(filepath.Dir(k.mod))
	for argv, want := range map[string]bool{
		"Beds":                     true, // a Mod folder here
		"./Beds":                   true,
		"test.beds":                false,
		"#abcd --dry-run":          false,
		"Beds --yes --token x":     false,
		"Beds --yes --dry-run":     true,
		"Beds --yes":               true, // a usage error
		"":                         true,
		"--version 1.2.3":          true,
		"--mod Beds":               true,
		"test.beds --help":         true,
		"test.beds --unknown-flag": true,
	} {
		if got := cmds.PublishOffline(append([]string{"workshop", "publish"}, strings.Fields(argv)...)); got != want {
			t.Errorf("PublishOffline(%q) = %v, want %v", argv, got, want)
		}
	}
	k.WriteFile(filepath.Join(k.Game, "Mods", "Beds", "About", "About.xml"), "<ModMetaData><name>Installed Beds</name><packageId>test.beds</packageId><supportedVersions><li>1.6</li></supportedVersions></ModMetaData>")
	k.MustRun("scan")
	out, code = cmds.Execute(k.App, []string{"workshop", "publish", "test.beds", "--new-item"})
	if code != cmds.ExitOK || !strings.Contains(out, "preview of publishing Installed Beds") {
		t.Fatalf("by reference (%d): %s", code, out)
	}
}

// Old Archo Monitor and --mod command lines never publish anything, and say what replaced them.
func TestPublishOldCommandLines(t *testing.T) {
	k := newPublishKit(t)
	t.Chdir(k.mod) // even from inside a Mod folder
	k.WriteFile(k.idFile(), "4242")
	for _, args := range []string{"", "--version 1.2.3", "--version 1.2.3 --new-item --visibility unlisted", "--item 4242 --note x", "--dry-run",
		"--yes --token x", "--mod Beds", "--mod . --yes --token x", ". --version 1.2.3"} {
		out, code := cmds.Execute(k.App, append([]string{"workshop", "publish"}, strings.Fields(args)...))
		if code != cmds.ExitUsage || !strings.Contains(out, "archo monitor publish") {
			t.Errorf("%q (%d): %s", args, code, out)
		}
	}
	if len(k.calls) != 0 {
		t.Fatalf("published: %+v", k.calls)
	}
}

// Every file of a big Mod can be listed in pages within the MCP limit.
func TestPublishShowPages(t *testing.T) {
	t.Parallel()
	k := newPublishKit(t)
	k.WriteFile(k.idFile(), "4242")
	for i := range 400 {
		k.WriteFile(filepath.Join(k.mod, "Textures", strings.Repeat("long", 12), fmt.Sprintf("f%03d.png", i)), "x")
	}
	out, _ := k.run()
	wantText(t, out, "… ", "(--show files)")
	if len(out) > 12<<10 {
		t.Errorf("the preview is %d bytes", len(out))
	}
	seen := 0
	for page := 1; ; page++ {
		out, code := k.run("--show", "files", "--page", fmt.Sprint(page))
		if code != cmds.ExitOK || len(out) > 14<<10 {
			t.Fatalf("page %d (%d, %d bytes)", page, code, len(out))
		}
		seen += strings.Count(out, ".png  1 B\n")
		if !strings.Contains(out, "next page: --page ") {
			if out, code := k.run("--show", "files", "--page", fmt.Sprint(page+1)); code != cmds.ExitUsage {
				t.Errorf("past the end (%d): %s", code, out)
			}
			break
		}
	}
	if seen != 400 {
		t.Errorf("the pages list %d files of 400", seen)
	}
}

// Archo Monitor's release sends what it always did under its new name: no token, stamped
// descriptions, its own title, strict content, and no MCP.
func TestMonitorPublishRelease(t *testing.T) {
	k := newPublishKit(t)
	root := filepath.Join(k.Root, "repo")
	built := filepath.Join(root, "monitor", "out", "ArchoMonitor")
	addWeeklyFixture(t, built)
	k.WriteFile(filepath.Join(built, "About", "About.xml"), "<ModMetaData><name>Monitor</name><supportedVersions><li>1.6</li><li>1.7</li></supportedVersions></ModMetaData>")
	for _, p := range []string{"LoadFolders.xml", "1.5/Assemblies/ArchoMonitor.dll", "1.6/Assemblies/ArchoMonitor.dll", "1.7/Assemblies/ArchoMonitor.dll", "Strings/English/x.xml"} {
		k.WriteFile(filepath.Join(built, filepath.FromSlash(p)), "synthetic")
	}
	k.WriteFile(filepath.Join(root, "UserGuide", "monitor-item.steam.txt"), "English")
	k.WriteFile(filepath.Join(root, "UserGuide", "monitor-item.zh-CN.steam.txt"), "zh")
	k.WriteFile(filepath.Join(root, "monitor", "About", "PublishedFileId.txt"), "81234\n")
	t.Chdir(root)
	argv := []string{"monitor", "publish", "--version", "1.2.3", "--note", "Release"}
	if out, code := cmds.ExecuteContext(cmds.ForMCP(context.Background()), k.App, argv); code != cmds.ExitError || len(k.calls) != 0 {
		t.Fatalf("over MCP (%d): %s", code, out)
	}
	k.lines = published(81234)
	if out, code := cmds.Execute(k.App, argv); code != cmds.ExitOK || !strings.HasPrefix(out, "ws:81234 Archo Monitor published") {
		t.Fatalf("(%d) %s", code, out)
	}
	r, files := k.last()
	if r.ID != 81234 || r.Title != "Archo Monitor" || r.Version != "1.2.3" || r.Note != "Release" || r.Visibility != nil || strings.Join(r.Tags, ",") != "Mod,1.6,1.7" ||
		r.Description != "English\n\nRimArcho v1.2.3" || len(r.Translations) != 1 || r.Translations[0].Description != "zh\n\nRimArcho v1.2.3" {
		t.Fatalf("%+v", r)
	}
	if files["About/PublishedFileId.txt"] != "81234\n" || len(files) != 9 || files["Corpus/translationmap.json.gz"] == "" || files["Corpus/corpus.json.gz"] == "" {
		t.Fatalf("%q", files)
	}
	if _, err := os.Stat(r.Content); err != nil {
		t.Errorf("the staging folder is kept for inspection: %v", err)
	}
	k.WriteFile(filepath.Join(built, "Common", "Assemblies", "x.dll"), "x")
	if out, code := cmds.Execute(k.App, argv); code != cmds.ExitError || !strings.Contains(out, "Common/Assemblies/x.dll") || len(k.calls) != 1 {
		t.Fatalf("a DLL only other Mods may have (%d): %s", code, out)
	}
	os.RemoveAll(filepath.Join(built, "Common"))
	k.WriteFile(filepath.Join(root, "monitor", "About", "PublishedFileId.txt"), "3835688284")
	if out, code := cmds.Execute(k.App, argv); code != cmds.ExitError || !strings.Contains(out, "retired") || len(k.calls) != 1 {
		t.Fatalf("the retired item (%d): %s", code, out)
	}
}
