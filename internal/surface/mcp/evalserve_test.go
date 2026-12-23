package mcp_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestEvalServe is not a test: scripts/mcp-eval/sets.mjs starts this test binary as an MCP
// server, so that a real client can work on a synthetic home whose Steam, recycle bin and
// game are testkit's fakes. RIMARCHO_MCP_EVAL is the folder it writes calls.jsonl and
// state.txt to; RIMARCHO_MCP_EVAL_TOOLS the tool set.
func TestEvalServe(t *testing.T) {
	out := os.Getenv("RIMARCHO_MCP_EVAL")
	if out == "" {
		t.Skip("started by scripts/mcp-eval/sets.mjs")
	}
	g, err := mcp.ParseGroup(os.Getenv("RIMARCHO_MCP_EVAL_TOOLS"))
	if err != nil {
		t.Fatal(err)
	}
	if repo := os.Getenv("RIMARCHO_MCP_EVAL_REPO"); repo != "" {
		t.Chdir(repo) // the client starts the server in its own folder; testkit reads testdata/
	}
	e := evalHome(t)
	state := func(name string) {
		var b strings.Builder
		for _, c := range [][]string{{"library", "--all"}, {"list", "--active", "--all"}, {"rule", "list"}, {"plan", "list"}, {"history"}, {"saves", "list", "--all"}} {
			text, _ := e.Run(c...)
			b.WriteString("== " + strings.Join(c, " ") + "\n" + text)
		}
		for _, pkg := range evalMods {
			text, _ := e.Run("mod", "pkg:"+pkg)
			b.WriteString("== mod " + pkg + "\n" + text)
		}
		files, _ := filepath.Glob(filepath.Join(e.UserData, "Config", "Mod_*.xml"))
		for _, f := range files {
			raw, _ := os.ReadFile(f)
			b.WriteString("== " + filepath.Base(f) + "\n" + string(raw) + "\n")
		}
		os.WriteFile(filepath.Join(out, name), []byte(b.String()), 0o644)
	}
	state("before.txt")
	state("state.txt")
	log, err := os.Create(filepath.Join(out, "calls.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	srv := mcp.New(e.App, g).SDK()
	srv.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			res, err := next(ctx, method, req)
			if r, ok := req.(*sdk.CallToolRequest); ok {
				row := map[string]any{"tool": r.Params.Name, "args": r.Params.Arguments}
				if err != nil {
					row["error"] = err.Error()
				} else if cr, ok := res.(*sdk.CallToolResult); ok {
					text := cr.Content[0].(*sdk.TextContent).Text
					row["isError"], row["bytes"] = cr.IsError, len(text)
					if cr.IsError {
						row["error"] = text
					}
				}
				b, _ := json.Marshal(row)
				log.Write(append(b, '\n'))
				state("state.txt")
			}
			return res, err
		}
	})
	if err := srv.Run(context.Background(), &sdk.StdioTransport{}); err != nil {
		t.Log(err)
	}
}

// evalMods are the Workshop Mods of evalHome, whose tags and aliases state.txt records.
var evalMods = []string{"dusty.frontierrifles", "smith.swordsandaxes", "volt.plasmaweapons", "fletcher.bows", "volt.laserpistols",
	"oak.cozyfurniture", "farm.morecattle", "farm.herbgarden", "night.quietnights", "pack.carryeverything"}

// evalHome is the home the comparison's tasks are about: HarmonyLogFixture's failing Mods, five
// weapon Mods (two not enabled) among others, two Mods updated an hour ago, a Mod with an
// options file, a save that needs a Mod that is not installed. The clock is the real one, as
// the client's is.
func evalHome(t *testing.T) *testkit.Env {
	e := testkit.New(t)
	e.Advance(time.Since(e.Now()))
	e.Advance(-5 * 24 * time.Hour)
	log := e.HarmonyLogFixture()
	gun := func(names ...string) map[string]string {
		var b strings.Builder
		for _, n := range names {
			b.WriteString("<ThingDef ParentName=\"BaseGun\"><defName>" + n + "</defName><label>" + n + "</label><weaponTags><li>Gun</li></weaponTags><equipmentType>Primary</equipmentType></ThingDef>")
		}
		return map[string]string{"Defs/Weapons.xml": "<Defs>" + b.String() + "</Defs>\n"}
	}
	thing := func(n, category string) map[string]string {
		return map[string]string{"Defs/Things.xml": "<Defs><ThingDef><defName>" + n + "</defName><category>" + category + "</category></ThingDef></Defs>\n"}
	}
	for _, m := range []struct {
		id, pkg, name string
		files         map[string]string
	}{
		{"3100000001", "dusty.frontierrifles", "Frontier Rifles", gun("Frontier_Carbine", "Frontier_Rifle")},
		{"3100000002", "smith.swordsandaxes", "Medieval Swords and Axes", gun("Med_Longsword", "Med_BattleAxe")},
		{"3100000003", "volt.plasmaweapons", "Plasma Weapons Expanded", gun("Plasma_Rifle", "Plasma_Cannon")},
		{"3100000004", "fletcher.bows", "Bows of the Rim", gun("Bow_Yew", "Bow_Compound")},
		{"3100000005", "volt.laserpistols", "Laser Pistols", gun("Laser_Pistol")},
		{"3100000006", "oak.cozyfurniture", "Cozy Furniture", thing("Cozy_Sofa", "Building")},
		{"3100000007", "farm.morecattle", "More Cattle", thing("Cattle_Highland", "Pawn")},
		{"3100000008", "farm.herbgarden", "Herb Garden", thing("Plant_Mint", "Plant")},
		{"3100000009", "night.quietnights", "Quiet Nights", nil},
		{"3100000010", "pack.carryeverything", "Carry Everything", nil},
	} {
		e.AddWorkshop(m.id, testkit.Mod{PackageID: m.pkg, Name: m.name, Author: "Tester", Files: m.files})
	}
	e.MustRun("scan")
	for _, p := range []string{"dusty.frontierrifles", "smith.swordsandaxes", "volt.plasmaweapons", "oak.cozyfurniture", "farm.morecattle", "farm.herbgarden", "pack.carryeverything"} {
		e.MustRun("enable", "pkg:"+p)
	}
	e.MustRun("save")
	e.WriteFile(filepath.Join(e.UserData, "Config", "Mod_3100000010_CarrySettings.xml"),
		"<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<SettingsBlock>\n  <ModSettings Class=\"Carry.CarrySettings\">\n    <allowAnimals>True</allowAnimals>\n    <maxWeight>35</maxWeight>\n  </ModSettings>\n</SettingsBlock>")
	e.Advance(5*24*time.Hour - 2*time.Hour)
	e.RecordLaunch(e.Now())
	e.WriteFile(filepath.Join(e.UserData, "Player.log"), log)
	os.Chtimes(filepath.Join(e.UserData, "Player.log"), e.Now(), e.Now())
	e.WriteSave("Tundra 2.rws", testkit.SaveSpec{Mods: []string{"brrainz.harmony", "ludeon.rimworld", "dusty.frontierrifles", "oak.cozyfurniture", "night.quietnights", "gone.oldmagic"},
		Names:    []string{"Harmony", "Core", "Frontier Rifles", "Cozy Furniture", "Quiet Nights", "Old Magic"},
		SteamIDs: []string{"", "", "3100000001", "3100000006", "3100000009", "2999999999"}, Ticks: 3_600_000, Faction: "Tundra", ModTime: e.Now()})
	e.Advance(time.Hour)
	for id, m := range map[string]testkit.Mod{
		"3100000006": {PackageID: "oak.cozyfurniture", Name: "Cozy Furniture", Author: "Tester", Files: map[string]string{"Defs/Things.xml": "<Defs><ThingDef><defName>Cozy_Sofa</defName><category>Building</category></ThingDef><ThingDef><defName>Cozy_Chair</defName><category>Building</category></ThingDef></Defs>\n"}},
		"3100000007": {PackageID: "farm.morecattle", Name: "More Cattle", Author: "Tester", Files: thing("Cattle_Angus", "Pawn")},
	} {
		e.AddWorkshop(id, m)
	}
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.MustRun("analyze")
	return e
}
