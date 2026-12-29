package view_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §4.5: a Workshop Mod's report carries its Workshop ID, the version, the scan's level and
// rules, DLL hashes and warning file metadata; Can it run offers "Send for review" on a high item of a
// Workshop Mod (not on a listed one), the details' "Can do" row offers it for any Workshop Mod,
// and sending posts exactly the preview.
func TestReportSuspiciousMod(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	dll := secDLL(t, "SecDownloadrun")
	e.AddWorkshop("3004", testkit.Mod{PackageID: "tester.fixer", Name: "Fixer", Files: map[string]string{"Assemblies/Fixer.dll": dll}})
	e.AddWorkshop("3005", testkit.Mod{PackageID: "tester.listed", Name: "Listed", Files: map[string]string{"Assemblies/Listed.dll": dll}})
	e.WriteMod(filepath.Join(e.Game, "Mods", "Local"), testkit.Mod{PackageID: "tester.local", Name: "Local", Files: map[string]string{"Assemblies/Local.dll": dll, "About/PublishedFileId.txt": "99123"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.fixer", "tester.listed", "tester.local")
	e.AddEnv(false)
	e.WriteFile(filepath.Join(e.Home, app.KnownBadFile), `{"entries":[{"workshop":"3005","reason":"test"}]}`)
	e.MustRun("scan")
	if _, _, err := e.App.SecurityScanLibrary(time.Minute); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(dll))

	p, err := view.BuildSuspect(e.App, "pkg:tester.fixer", "  seen on\na re-upload ")
	if err != nil {
		t.Fatal(err)
	}
	var s feedback.Suspect
	if err := json.Unmarshal([]byte(p.Body), &s); err != nil {
		t.Fatal(err)
	}
	if s.Workshop != "3004" || s.Level != "high" || s.Note != "seen on a re-upload" || s.Format != 1 || s.App == "" ||
		len(s.DLLs) != 1 || s.DLLs[0] != hex.EncodeToString(sum[:]) || len(s.Rules) == 0 || s.Rules[0].Rule != "download-run" {
		t.Fatalf("report %+v", s)
	}
	for _, never := range []string{e.Home, e.Game, "tester.fixer", "Mods"} {
		if strings.Contains(p.Body, never) {
			t.Fatalf("the report holds %q:\n%s", never, p.Body)
		}
	}
	if len(p.Files) != 1 || p.Files[0].Path != "Assemblies/Fixer.dll" || p.Files[0].SHA256 != s.DLLs[0] || p.Files[0].Size != int64(len(dll)) || len(s.Files) != 1 || s.Files[0].Path != "file-1" || strings.Contains(p.Body, "Fixer.dll") {
		t.Fatalf("warning files: %+v / %+v", p.Files, s.Files)
	}
	if p.Steam != "https://steamcommunity.com/sharedfiles/filedetails/?id=3004" {
		t.Fatalf("steam %q", p.Steam)
	}
	if _, err := view.BuildSuspect(e.App, "pkg:tester.local", ""); err == nil || !strings.Contains(err.Error(), "Workshop") {
		t.Fatalf("a local Mod: %v", err)
	}

	// Can it run: send for review on the Workshop Mod's high item only
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	offered := map[string]bool{}
	for _, it := range checkedNeeds(t, e.App, st, ps).Items {
		for _, a := range it.Actions {
			if a.Kind == view.ActReportSuspect {
				offered[it.Text] = true
				// Feedback's kind opens on the Workshop item (16 §2.14)
				if len(a.Refs) != 1 || a.Refs[0] != "ws:3004" || a.Key != "R" {
					t.Fatalf("send for review %+v", a)
				}
			}
		}
	}
	// Feedback's picker: the Workshop Mods only, by name
	ch := view.SuspectChoicesOf(st)
	ids := map[string]string{}
	for _, c := range ch.Mods {
		ids[c.ID] = c.Text
	}
	if len(ids) != 2 || ids["3004"] != "Fixer" || ids["3005"] != "Listed" || ch.Label == "" {
		t.Fatalf("choices %+v", ch)
	}
	if view.SuspectRef("3004") != "ws:3004" || view.SuspectRef("ws:3004") != "ws:3004" {
		t.Fatal("SuspectRef")
	}
	if p, err := view.BuildSuspect(e.App, view.SuspectRef("3004"), ""); err != nil || p.Name != "Fixer" {
		t.Fatalf("by Workshop ID: %v %v", p, err)
	}
	if !offered["Fixer can download files and start programs"] || len(offered) != 1 {
		t.Fatalf("send for review offered on %v", offered)
	}

	// the details' can do row: the Workshop Mods, not the local one
	for name, want := range map[string]bool{"pkg:tester.fixer": true, "pkg:tester.listed": true, "pkg:tester.local": false} {
		m, err := st.Ix.ResolveOne(name)
		if err != nil {
			t.Fatal(err)
		}
		got := false
		for _, f := range view.ModFields(e.App, st, m, nil) {
			for _, a := range f.Actions {
				got = got || a.Act == view.FieldActSuspect && a.Arg != ""
			}
		}
		if got != want {
			t.Errorf("%s: report offered %v", name, got)
		}
	}
	// Mod library details share the row (16 §4.1)
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	inLib := false
	for _, l := range lib.Lineages {
		for _, i := range l.Instances {
			if i.WorkshopID != "3004" {
				continue
			}
			for _, f := range view.LibFields(e.App, lib, i, nil) {
				for _, a := range f.Actions {
					inLib = inLib || a.Act == view.FieldActSuspect && a.Arg == "ws:3004"
				}
			}
		}
	}
	if !inLib {
		t.Error("Mod library details do not offer the report")
	}
	if panel, _ := view.BuildSecurityPanel(e.App, "pkg:tester.listed"); panel.Report != "" {
		t.Fatal("a listed Mod's panel offers the report")
	}
	if panel, _ := view.BuildSecurityPanel(e.App, "pkg:tester.fixer"); panel.Report == "" {
		t.Fatal("the panel does not offer the report")
	}

	// sending posts the preview, and says it is reviewed by hand
	var got string
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		if r.URL.Path != "/suspect" || !strings.HasPrefix(r.Header.Get("User-Agent"), "RimArcho/") {
			http.Error(w, `{"error":"client"}`, http.StatusForbidden)
			return
		}
		if strings.Contains(got, "slow") {
			w.WriteHeader(429)
			w.Write([]byte(`{"error":"slow_down"}`))
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer relay.Close()
	t.Setenv("RIMARCHO_SUSPECT_URL", relay.URL+"/suspect")
	for _, body := range []string{"", strings.Replace(p.Body, "file-1", "Other.dll", 1)} {
		if _, err := view.SendSuspect(context.Background(), e.App, "pkg:tester.fixer", "note", body); err == nil || got != "" {
			t.Fatalf("unchecked stale preview was sent: %q %v", got, err)
		}
	}
	original := s
	original.Note = ""
	sent, err := view.SendSuspect(context.Background(), e.App, "pkg:tester.fixer", "seen on a re-upload", original.Body())
	if err != nil {
		t.Fatal(err)
	}
	var back feedback.Suspect
	json.Unmarshal([]byte(got), &back)
	if back.Body() != p.Body {
		t.Fatalf("posted report differs from preview: %s", got)
	}
	if back.Workshop != "3004" || back.Note != "seen on a re-upload" || len(back.DLLs) != 1 {
		t.Fatalf("posted %s", got)
	}
	if sent.Done != "Sent for review" || !strings.Contains(sent.After, "known-bad list") {
		t.Fatalf("after sending %+v", sent)
	}
	if _, err := view.SendSuspect(context.Background(), e.App, "pkg:tester.fixer", "slow"); err == nil || !strings.Contains(err.Error(), "One report a minute") {
		t.Fatalf("a refusal: %v", err)
	}

	// the CLI: shows, sends only with --send
	got = ""
	out := e.MustRun("security", "report", "pkg:tester.fixer", "--note", "from the CLI")
	if got != "" || !strings.Contains(out, "nothing was sent") || !strings.Contains(out, `"workshop": "3004"`) || !strings.Contains(out, "--send") {
		t.Fatalf("security report:\n%s (posted %q)", out, got)
	}
	out = e.MustRun("security", "report", "pkg:tester.fixer", "--note", "from the CLI", "--send")
	if !strings.Contains(got, `"note":"from the CLI"`) || !strings.Contains(out, "sent for review") || !strings.Contains(out, "filedetails/?id=3004") {
		t.Fatalf("security report --send:\n%s (posted %q)", out, got)
	}
}
