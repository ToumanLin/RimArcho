package cmds_test

import (
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 13 §4.2: a folder setting takes an absolute path (a relative one is a usage error), and
// config set only points there: it creates and carries nothing (folder move carries).
func TestRule13FolderKeysAbsoluteAndOnlyPoint(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for _, k := range []string{"lock.dir", "subscribed.dir", "steamcmd-mods.dir", "saves.backup_dir", "monitor.dir", "looks.dir", "local.dir", "pack.dir"} {
		if out, code := e.Run("config", "set", k, filepath.Join("rel", "x")); code != cmds.ExitUsage || !strings.Contains(out, k+" must be an absolute folder path") {
			t.Errorf("config set %s rel/x: exit %d\n%s", k, code, out)
		}
	}
	for _, k := range []string{"lock.dir", "subscribed.dir", "steamcmd-mods.dir", "saves.backup_dir", "pack.dir"} {
		dir := filepath.Join(e.Root, "rule13w3b-"+strings.ReplaceAll(k, ".", "-"))
		e.MustRun("config", "set", k, dir)
		if got := cmds.Setting(e.App, k); got != dir {
			t.Errorf("%s = %q, want %q", k, got, dir)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("config set %s created or filled %s (%v)", k, dir, err)
		}
	}
}

// 13 §4.2: archo typed in a process with inherited origin agent or mcp may turn usage.ping
// and facts.share off, never on.
func TestRule13ConsentRefusedToAgentOriginShell(t *testing.T) {
	e := testkit.New(t)
	shell := cmds.FromShell(context.Background())
	for _, origin := range []string{oplog.Agent, oplog.MCP} {
		t.Setenv(oplog.EnvVar, origin)
		for _, k := range []string{"usage.ping", "facts.share"} {
			if out, code := cmds.ExecuteContext(shell, e.App, []string{"config", "set", k, "on"}); code != cmds.ExitError || !strings.Contains(out, "only the player") || cmds.Setting(e.App, k) == "on" {
				t.Errorf("origin %s, %s on: exit %d\n%s", origin, k, code, out)
			}
			if out, code := cmds.ExecuteContext(shell, e.App, []string{"config", "set", k, "off"}); code != cmds.ExitOK || cmds.Setting(e.App, k) != "off" {
				t.Errorf("origin %s, %s off: exit %d\n%s", origin, k, code, out)
			}
		}
	}
}

// 13 §4.5: archo monitor publish refuses a prerelease or non-X.Y.Z version even with
// --dry-run, before any data folder opens.
func TestRule13MonitorPublishPrereleaseRefusedInDryRun(t *testing.T) {
	t.Parallel()
	desc := filepath.Join(t.TempDir(), "description.txt")
	if err := os.WriteFile(desc, []byte("Archo Monitor"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"1.2.3-rc1", "dev"} {
		argv := []string{"monitor", "publish", "--version", v, "--description", desc, "--dry-run"}
		if !cmds.PublishOffline(argv) {
			t.Errorf("%q would open the data folder", argv)
		}
		bare := &app.App{Home: filepath.Join(t.TempDir(), "absent")}
		if out, code := cmds.Execute(bare, argv); code != cmds.ExitUsage || !strings.Contains(out, "must look like X.Y.Z") {
			t.Errorf("%q: exit %d\n%s", argv, code, out)
		}
	}
}

// 13 §4.5: the Archo Monitor page image is the --preview file when given, over the
// repository GIF.
func TestRule13MonitorPublishPreviewFlagWins(t *testing.T) {
	root := rule13w3bMonitorRepo(t)
	rule13w3bWrite(t, filepath.Join(root, "monitor", "About", "PublishedFileId.txt"), "81234\n")
	rule13w3bWrite(t, filepath.Join(root, filepath.FromSlash("docs/assets/release-post/workshop-preview.gif")), "GIF89a synthetic")
	pic := filepath.Join(t.TempDir(), "page.png")
	rule13w3bWrite(t, pic, "PNG synthetic")
	t.Chdir(root)
	bare := &app.App{Home: filepath.Join(t.TempDir(), "absent")}
	out, code := cmds.Execute(bare, []string{"monitor", "publish", "--version", "1.2.3", "--preview", pic, "--dry-run"})
	if code != cmds.ExitOK || !strings.Contains(out, "preview: "+pic) {
		t.Fatalf("exit %d, want preview: %s\n%s", code, pic, out)
	}
}

// 13 §4.5: a first Archo Monitor publish (--new-item) says to set
// updatechannel.MonitorWorkshopItem to the new item.
func TestRule13MonitorPublishNewItemNamesUpdateChannel(t *testing.T) {
	k := newPublishKit(t)
	root := rule13w3bMonitorRepo(t)
	t.Chdir(root)
	addWeeklyFixture(t, filepath.Join(root, "monitor", "out", "ArchoMonitor"))
	k.lines = created(81300)
	out, code := cmds.Execute(k.App, []string{"monitor", "publish", "--version", "1.2.3", "--new-item"})
	if code != cmds.ExitOK || !strings.Contains(out, "set updatechannel.MonitorWorkshopItem to 81300") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

// rule13w3bMonitorRepo is a repository root with a built Archo Monitor and its description.
func rule13w3bMonitorRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for path, text := range map[string]string{
		"monitor/out/ArchoMonitor/About/About.xml":                 "<ModMetaData><name>Monitor</name><supportedVersions><li>1.6</li></supportedVersions></ModMetaData>",
		"monitor/out/ArchoMonitor/1.5/Assemblies/ArchoMonitor.dll": "synthetic",
		"monitor/out/ArchoMonitor/1.6/Assemblies/ArchoMonitor.dll": "synthetic",
		"monitor/out/ArchoMonitor/1.7/Assemblies/ArchoMonitor.dll": "synthetic",
		"monitor/out/ArchoMonitor/Strings/English/x.xml":           "synthetic",
		"monitor/out/ArchoMonitor/LoadFolders.xml":                 "synthetic",
		"UserGuide/monitor-item.steam.txt":                         "English",
	} {
		rule13w3bWrite(t, filepath.Join(root, filepath.FromSlash(path)), text)
	}
	return root
}

func rule13w3bWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 13 §4.2: archo guide with an unknown topic is a usage error.
func TestRule13GuideUnknownTopicIsUsageError(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	if out, code := e.Run("guide", "nope"); code != cmds.ExitUsage || !strings.Contains(out, `unknown guide topic "nope"`) {
		t.Fatalf("guide nope: exit %d\n%s", code, out)
	}
}

// 13 §4.2: archo workshop vote typed in a process whose inherited origin is mcp (one an MCP
// server started) is refused and casts nothing.
func TestRule13WorkshopVoteRefusesMCPOrigin(t *testing.T) {
	e, calls := voteEnv(t)
	t.Setenv(oplog.EnvVar, oplog.MCP)
	if out, code := cmds.ExecuteContext(cmds.FromShell(context.Background()), e.App, []string{"workshop", "vote", "ws:8100", "up"}); code != cmds.ExitError || len(*calls) != 0 {
		t.Fatalf("shell with origin mcp: exit %d %s %q", code, out, *calls)
	}
}

func addWeeklyFixture(t *testing.T, root string) {
	t.Helper()
	d := filepath.Join(root, "Corpus")
	if err := os.MkdirAll(d, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"corpus.json.gz", "translationmap.json.gz"} {
		f, err := os.Create(filepath.Join(d, name))
		if err != nil {
			t.Fatal(err)
		}
		w := gzip.NewWriter(f)
		if _, err = w.Write([]byte("{}")); err != nil {
			t.Fatal(err)
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
