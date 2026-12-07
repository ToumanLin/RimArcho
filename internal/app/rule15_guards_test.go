package app_test

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule15ReadJSON reads one of Pi's configuration files written by WriteAgentConfig.
func rule15ReadJSON(t *testing.T, a *app.App, name string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(a.AgentConfigDir(), "pi", name))
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return v
}

// 15 §7.2: each start writes models.json with one provider `archo-model`, apiKey
// `$ARCHO_AGENT_API_KEY` (never the key), a 128,000-token context and a 16,384-token reply
// limit; settings.json makes that model the default with install telemetry off; mcp.json starts
// this program folder's archo mcp with ARCHO_ORIGIN=agent in its environment.
// The status is built here, not read, so the test never asks Credential Manager.
func TestRule15AgentPiConfigFiles(t *testing.T) {
	e := testkit.New(t)
	a := e.App
	a.SelfProgram = t.TempDir()
	s := app.AgentStatus{API: "anthropic-messages", BaseURL: "https://api.example.test/v1", Model: "rule15-model", Thinking: "off"}
	if err := a.WriteAgentConfig(s); err != nil {
		t.Fatal(err)
	}
	provs := rule15ReadJSON(t, a, "models.json")["providers"].(map[string]any)
	if len(provs) != 1 {
		t.Fatalf("providers: %v", provs)
	}
	prov, _ := provs["archo-model"].(map[string]any)
	if prov == nil || prov["apiKey"] != "$ARCHO_AGENT_API_KEY" || prov["api"] != "anthropic-messages" {
		t.Fatalf("provider archo-model: %v", provs)
	}
	models := prov["models"].([]any)
	m := models[0].(map[string]any)
	if len(models) != 1 || m["id"] != "rule15-model" || m["contextWindow"] != float64(128000) || m["maxTokens"] != float64(16384) || m["reasoning"] != false {
		t.Fatalf("model: %v", models)
	}
	set := rule15ReadJSON(t, a, "settings.json")
	if set["defaultProvider"] != "archo-model" || set["defaultModel"] != "rule15-model" || set["defaultThinkingLevel"] != "off" || set["enableInstallTelemetry"] != false {
		t.Fatalf("settings: %v", set)
	}
	srv := rule15ReadJSON(t, a, "mcp.json")["mcpServers"].(map[string]any)["archo"].(map[string]any)
	env, _ := srv["env"].(map[string]any)
	if env["ARCHO_ORIGIN"] != "agent" {
		t.Fatalf("mcp env: %v", srv["env"])
	}
	want := "archo"
	if runtime.GOOS == "windows" {
		want = "archo.exe"
	}
	if cmd := srv["command"].(string); filepath.Dir(cmd) != filepath.Clean(a.SelfProgram) || filepath.Base(cmd) != want {
		t.Fatalf("mcp command %q", cmd)
	}
}

// 15 §7.1, §7.2: a bundle zip may hold only the listed root names and must hold the manifest,
// node.exe, package.json and Pi's cli.js; agent.api offers four formats with
// openai-completions first (the default); agent.base_url takes only an http(s) URL with a host.
func TestRule15AgentLayoutAPIsAndBaseURL(t *testing.T) {
	files := []string{"archo-agent.cmd", "archo-agent.json", "package.json", "extensions", "node", "pi", "README.md", "LICENSE", "THIRD_PARTY.md"}
	if !slices.Equal(app.AgentLayout.Files, files) {
		t.Errorf("AgentLayout.Files = %q, want %q", app.AgentLayout.Files, files)
	}
	req := []string{"archo-agent.json", "node/node.exe", "package.json", "pi/node_modules/@earendil-works/pi-coding-agent/dist/bundle/cli.js"}
	if !slices.Equal(app.AgentLayout.Required, req) {
		t.Errorf("AgentLayout.Required = %q, want %q", app.AgentLayout.Required, req)
	}
	// a zip without node.exe is refused
	p := filepath.Join(t.TempDir(), "b.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, n := range []string{"archo-agent.json", "package.json", "pi/node_modules/@earendil-works/pi-coding-agent/dist/bundle/cli.js"} {
		ew, _ := w.Create(n)
		ew.Write([]byte("x"))
	}
	w.Close()
	f.Close()
	if err := selfupdate.ExtractLayout(p, filepath.Join(t.TempDir(), "out"), app.AgentLayout); err == nil {
		t.Error("a bundle without node/node.exe was extracted")
	}
	if want := []string{"openai-completions", "anthropic-messages", "openai-responses", "google-generative-ai"}; !slices.Equal(app.AgentAPIs, want) {
		t.Errorf("AgentAPIs = %q, want %q", app.AgentAPIs, want)
	}
	for v, ok := range map[string]bool{"": true, "https://api.example.test/v1": true, "http://127.0.0.1:8080": true,
		"ftp://api.example.test": false, "api.example.test/v1": false, "https://": false} {
		if err := app.CheckAgentBaseURL(v); (err == nil) != ok {
			t.Errorf("CheckAgentBaseURL(%q) = %v", v, err)
		}
	}
}

// 15 §7.1: installing when the installed version is not older than the latest release changes
// nothing and downloads nothing (AG2). The release service is a loopback fake (RIMARCHO_AGENT_API).
func TestRule15AgentInstallUpToDateDownloadsNothing(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Archo Agent is built for Windows only")
	}
	e := testkit.New(t)
	a := e.App
	ctx := context.Background()
	zipPath := agentZip(t, t.TempDir(), "0.3.0", nil)
	if _, err := a.InstallAgent(ctx, zipPath, nil); err != nil {
		t.Fatal(err)
	}
	var assets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases/latest" {
			name := app.AgentZipName("0.3.0", runtime.GOOS, runtime.GOARCH)
			io.WriteString(w, `{"tag_name":"v0.3.0","assets":[{"name":"`+name+`","browser_download_url":"http://`+r.Host+`/`+name+`","size":10},`+
				`{"name":"`+name+`.sha256","browser_download_url":"http://`+r.Host+`/`+name+`.sha256","size":10}]}`)
			return
		}
		assets = append(assets, r.URL.Path)
		http.Error(w, "not served", http.StatusNotFound)
	}))
	defer srv.Close()
	t.Setenv(app.AgentAPIEnv, srv.URL)
	// current.txt, not AgentStatus: the test never asks Credential Manager
	current := func() string {
		b, _ := os.ReadFile(filepath.Join(a.AgentBundlesDir(), "current.txt"))
		return string(b)
	}
	before := current()
	m, err := a.InstallAgent(ctx, "", nil)
	if err != nil || m.Version != "0.3.0" {
		t.Fatalf("install with no newer release: %+v %v", m, err)
	}
	if len(assets) > 0 {
		t.Fatalf("downloaded %q although the installed version is not older", assets)
	}
	if after := current(); after != before || !strings.HasPrefix(after, "0.3.0") {
		t.Fatalf("bundle changed: %s -> %s", before, after)
	}
}

// 15 §7.1, AG1: with no network an install fails and leaves nothing under the bundles folder;
// a bundle whose archo-agent.json is not named archo-agent is refused; Remove deletes the
// bundles only, and the agent's folder in the data directory stays.
func TestRule15AgentInstallRefusalsAndRemove(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Archo Agent is built for Windows only")
	}
	e := testkit.New(t)
	a := e.App
	ctx := context.Background()
	t.Setenv(app.AgentAPIEnv, "") // the real service, which the offline fixture cannot reach
	if _, err := a.InstallAgent(ctx, "", nil); err == nil {
		t.Fatal("installed with no network")
	}
	rule15NoBundle := func(when string) {
		t.Helper()
		entries, _ := os.ReadDir(a.AgentBundlesDir())
		if len(entries) > 0 {
			t.Fatalf("%s: bundles folder holds %d entries", when, len(entries))
		}
	}
	rule15NoBundle("offline install")
	other := agentZip(t, t.TempDir(), "0.4.0", map[string]string{"./archo-agent.json": `{"name":"other","version":"0.4.0"}`})
	if _, err := a.InstallAgent(ctx, other, nil); err == nil {
		t.Fatal("installed a bundle whose manifest is not archo-agent")
	}
	rule15NoBundle("foreign manifest")

	if _, err := a.InstallAgent(ctx, agentZip(t, t.TempDir(), "0.4.0", nil), nil); err != nil {
		t.Fatal(err)
	}
	a.SelfProgram = t.TempDir()
	if err := a.WriteAgentConfig(app.AgentStatus{API: "openai-completions", BaseURL: "https://api.example.test", Model: "m", Thinking: "high"}); err != nil {
		t.Fatal(err)
	}
	if err := a.RemoveAgent(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(a.AgentBundlesDir(), "current.txt")); !os.IsNotExist(err) {
		t.Fatalf("bundle kept after remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(a.AgentConfigDir(), "pi", "models.json")); err != nil {
		t.Fatalf("the agent's own folder went with the bundles: %v", err)
	}
}
