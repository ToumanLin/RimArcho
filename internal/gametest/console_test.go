package gametest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

func TestConsoleLog(t *testing.T) {
	var output bytes.Buffer
	c, err := newConsoleLog(&output, "1.7.4985 rev1269", time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	// Levels padded to five characters as Waylith writes them (FATAL: two spaces also parse).
	input := "03:36:12  INFO Loading\r\n03:36:12  WARN A warning\r\n" +
		"03:36:12 ERROR An exception\r\n03:36:12    at Example.Mod.Tick()\r\n" +
		"03:36:12 Details\r\nuntimed continuation\r\n" +
		"03:36:12 DEBUG Debug\r\n03:36:12 TRACE Trace\r\n" +
		"03:36:12  FATAL Fatal\r\n03:36:12  CRIT Critical"
	// Split timestamps, messages and CRLF pairs across writes.
	for _, b := range []byte(input) {
		if _, err := c.Write([]byte{b}); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(output.String(), "2026-10-24 03:36:12.000  ERROR [Console] An exception\n   at Example.Mod.Tick()\nDetails\n") {
		t.Fatalf("streamed output: %q", output.String())
	}
	if err := c.flush(); err != nil {
		t.Fatal(err)
	}
	f, err := logs.Parse(strings.NewReader(output.String()))
	if err != nil {
		t.Fatal(err)
	}
	if !f.Waylith || f.Version != "1.7.4985 rev1269" || len(f.Entries) != 7 {
		t.Fatalf("parsed log: %+v", f)
	}
	for i, level := range []string{"INFO", "WARN", "ERROR", "DEBUG", "TRACE", "FATAL", "CRIT"} {
		if f.Entries[i].Level != level {
			t.Errorf("entry %d: %+v", i, f.Entries[i])
		}
	}
	e := f.Entries[2]
	if e.Message != "An exception" || len(e.Frames) != 1 || e.Frames[0].Type != "Example.Mod" ||
		len(e.Extra) != 2 || e.Extra[0] != "Details" || e.Extra[1] != "untimed continuation" {
		t.Fatalf("exception: %+v", e)
	}
}

// 20 §2: the native Linux 1.7 game colours its console with ANSI escapes; the run's Player.log
// is written without them, so its messages and stacks parse as on Windows (Linux VM 12-10:
// a coloured log had no error clusters).
func TestRule20ConsoleLogDropsColours(t *testing.T) {
	var output bytes.Buffer
	c, err := newConsoleLog(&output, "1.7.5028 rev893", time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	input := "\x1b[90m\x1b[22m09:11:18 \x1b[31m\x1b[1mERROR \x1b[37m\x1b[22mException in Example.Mod: broken\n" +
		"\x1b[90m\x1b[22m09:11:18\x1b[90m\x1b[22m    at Example.Mod.Tick() [0x1]\n" +
		"\x1b[90m\x1b[22m09:11:19 \x1b[33m\x1b[1m WARN \x1b[37m\x1b[22mA warning\n"
	if _, err := c.Write([]byte(input)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "\x1b") {
		t.Fatalf("escapes kept: %q", output.String())
	}
	f, err := logs.Parse(strings.NewReader(output.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Entries) != 2 || f.Entries[0].Level != "ERROR" || f.Entries[0].Message != "Exception in Example.Mod: broken" ||
		len(f.Entries[0].Frames) != 1 || f.Entries[1].Level != "WARN" {
		t.Fatalf("parsed: %q", output.String())
	}
}

// TestConsoleLogEncoding covers the decoding path of 20 \u00a72: UTF-8 from the startup hook stays
// as it is, and a line in the ANSI code page (the hook did not run) is decoded, not mangled.
// The input is Chinese, Japanese and Thai Mod text, plus a line in Windows-1252.
func TestConsoleLogEncoding(t *testing.T) {
	var output bytes.Buffer
	c, err := newConsoleLog(&output, "1.7.5014 rev1195", time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	c.decode = func(b []byte) string {
		s, err := charmap.Windows1252.NewDecoder().Bytes(b)
		if err != nil {
			t.Fatal(err)
		}
		return string(s)
	}
	input := "10:00:00  INFO Loading \u4e2d\u6587\u6a21\u7ec4\u540d \u65e5\u672c\u8a9e\u306eMod \u0e44\u0e17\u0e22\r\n" +
		"10:00:01 ERROR Exception in \u6c49\u5316\u8865\u4e01.Patch: \u9519\u8bef\r\n" +
		"10:00:01    at \u4e2d\u6587.Mod.Tick()\r\n" +
		"10:00:02  WARN Caf\xe9 Mod \xab1252\xbb\r\n"
	// Split multi-byte characters across writes.
	for _, b := range []byte(input) {
		if _, err := c.Write([]byte{b}); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.flush(); err != nil {
		t.Fatal(err)
	}
	if !utf8.Valid(output.Bytes()) {
		t.Fatalf("output is not UTF-8: %q", output.String())
	}
	f, err := logs.Parse(strings.NewReader(output.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Entries) != 3 {
		t.Fatalf("parsed log: %+v", f)
	}
	for i, want := range []string{"Loading \u4e2d\u6587\u6a21\u7ec4\u540d \u65e5\u672c\u8a9e\u306eMod \u0e44\u0e17\u0e22", "Exception in \u6c49\u5316\u8865\u4e01.Patch: \u9519\u8bef", "Caf\u00e9 Mod \u00ab1252\u00bb"} {
		if f.Entries[i].Message != want {
			t.Errorf("entry %d: %q, want %q", i, f.Entries[i].Message, want)
		}
	}
	if fr := f.Entries[1].Frames; len(fr) != 1 || fr[0].Type != "\u4e2d\u6587.Mod" {
		t.Errorf("frames: %+v", fr)
	}
}

// TestConsoleHookBuilt fails when StartupHook.cs changed without consolehook/build.ps1.
func TestConsoleHookBuilt(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("consolehook", "StartupHook.cs"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("consolehook", "source.sha256"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n")))
	if got := hex.EncodeToString(sum[:]); got != strings.TrimSpace(string(want)) {
		t.Fatalf("StartupHook.cs hashes to %s, built from %s: run pwsh internal/gametest/consolehook/build.ps1", got, want)
	}
	if !bytes.Contains(consoleHook, []byte("StartupHook")) || !bytes.Contains(consoleHook, []byte("set_OutputEncoding")) {
		t.Fatal("embedded hook lacks StartupHook.Initialize setting Console.OutputEncoding")
	}
}

// TestRule20ConsoleLogKeepsTheModPrefix: 20 §2: a 1.7 test run's log, converted from the game's
// console, keeps the "[Mod]" prefix a message starts with, as the game's own log file does
// after its category ("ERROR [Verse] [Integrated Implants] Patch operation … failed"): the
// console has no category, and the log reader took the Mod's name for it, so the run's patch
// failures named no Mod (1.1.11 V2 bug 3, matched by text since; why: nits-1111). A probe's
// line is still found after the stand-in category.
func TestRule20ConsoleLogKeepsTheModPrefix(t *testing.T) {
	var output bytes.Buffer
	c, err := newConsoleLog(&output, "1.7.5028 rev893", time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write([]byte("04:09:32 ERROR [Integrated Implants] Patch operation Verse.PatchOperationAdd(/Defs/HediffDef[defName=\"Coagulator\"]) failed\n04:09:33  INFO [Probe] RESULT ok\n")); err != nil {
		t.Fatal(err)
	}
	f, err := logs.Parse(strings.NewReader(output.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Entries) != 2 || !strings.HasPrefix(f.Entries[0].Message, "[Integrated Implants] Patch operation") {
		t.Fatalf("parsed: %+v\n%s", f.Entries, output.String())
	}
	lines := strings.Split(output.String(), "\n")
	if text, ok := ProbeLine(lines[len(lines)-2]); !ok || text != "RESULT ok" {
		t.Errorf("probe line %q: %q %v", lines[len(lines)-2], text, ok)
	}
	if text, ok := ProbeLine("2026-11-05 03:36:12.000  INFO [Probe] RESULT ok"); !ok || text != "RESULT ok" {
		t.Errorf("a run's log from before the category: %q %v", text, ok)
	}
}
