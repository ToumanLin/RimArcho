package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkshopPageToBBCode(t *testing.T) {
	t.Parallel()
	page := `<html><body><div class="workshopItemTitle">标题</div>
<div class="workshopItemDescription" id="highlightContent"><div class="bb_h1">One</div>Text [not a tag] [/noparse]<br>` +
		`<span class="bb_strike">old</span> <u>u</u> <i>i</i><br>` +
		`<a class="bb_link" href="https://steamcommunity.com/linkfilter/?url=https%3A%2F%2Fexample.invalid%2Fa%3Fb%3D1"><img src="https://i.imgur.com/x.png"></a>` +
		`<a class="bb_link" href="https://steamcommunity.com/linkfilter/?u=https%3A%2F%2Fdiscord.gg%2Fx">Discord</a> <span class="bb_link_host">[discord.gg]</span> ` +
		`<img src="https://community.cloudflare.steamstatic.com/economy/emoticon/steamhappy" alt=":steamhappy:" class="emoticon">` +
		`<div class="sharedFilePreviewYouTubeVideo sizeFull" id="abc"><img src="https://img.youtube.com/vi/abc/0.jpg"></div><iframe src="https://www.youtube.com/embed/abc"></iframe>` +
		`<ol><li>first</li><li>second</li></ol>` +
		`<blockquote class="bb_blockquote">quoted</blockquote>` +
		`<div class="bb_code">a := [b]x[/b]<br>b</div>` +
		`<hr>` +
		`<div class="bb_table"><div class="bb_table_tr"><div class="bb_table_th">H</div></div><div class="bb_table_tr"><div class="bb_table_td">C</div></div></div>` +
		`<a href="https://steamcommunity.com/sharedfiles/filedetails/?id=1">inner</a><script>x()</script></div></body></html>`
	title, got, err := parseWorkshopPage(strings.NewReader(page))
	if err != nil || title != "标题" {
		t.Fatalf("%q %v", title, err)
	}
	want := "[h1]One[/h1]\nText [noparse][[/noparse]not a tag] [noparse][[/noparse]/noparse]\n" +
		"[strike]old[/strike] [u]u[/u] [i]i[/i]\n" +
		"[url=https://example.invalid/a?b=1][img]https://i.imgur.com/x.png[/img][/url]" +
		"[url=https://discord.gg/x]Discord[/url]  :steamhappy:\n" +
		"[olist]\n[*]first\n[*]second[/olist]\n" +
		"[quote]quoted[/quote]\n" +
		"[code]a := [b]x[/b]\nb[/code]\n" +
		"[hr][/hr]\n" +
		"[table][tr][th]H[/th][/tr][tr][td]C[/td][/tr][/table]\n" +
		"[url=https://steamcommunity.com/sharedfiles/filedetails/?id=1]inner[/url]"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if _, _, err := parseWorkshopPage(strings.NewReader("<html><body>error page</body></html>")); err != errNoPageDescription {
		t.Fatalf("no description: %v", err)
	}
}

// The real pages (testdata/workshoppage, read on 2026-12-03): a Chinese translation of an
// English default, and an untranslated page whose outside links carry Steam's host labels.
func TestWorkshopPageFixtures(t *testing.T) {
	t.Parallel()
	load := func(id string) (page, def string) {
		dir := filepath.Join("testdata", "workshoppage")
		b, err := os.ReadFile(filepath.Join(dir, id+".schinese.html"))
		if err != nil {
			t.Fatal(err)
		}
		var d struct{ Description string }
		j, err := os.ReadFile(filepath.Join(dir, id+".details.json"))
		if err != nil || json.Unmarshal(j, &d) != nil {
			t.Fatal(id, err)
		}
		return string(b), d.Description
	}
	page, def := load("3807251471")
	title, desc, err := parseWorkshopPage(strings.NewReader(page))
	if err != nil || title != "武器基站" || !strings.Contains(desc, "[h2]常见问题[/h2]") || !strings.Contains(desc, "[b]内置电池[/b]") {
		t.Fatalf("translated page: %q %v\n%s", title, err, desc)
	}
	if sameText(desc, def) || textLang(desc) != "zh" || textLang(def) != "en" {
		t.Fatalf("a translation counts as the default text (%s, %s)", textLang(desc), textLang(def))
	}
	page, def = load("2023507013")
	_, desc, err = parseWorkshopPage(strings.NewReader(page))
	if err != nil || !sameText(desc, def) {
		t.Fatalf("untranslated page differs from its default text: %v\n%s", err, desc)
	}
	if strings.Contains(desc, "[github.com]") || !strings.Contains(desc, "[url=https://github.com/Vanilla-Expanded/VanillaExpandedFramework/wiki]") {
		t.Fatalf("link host labels or link filter left:\n%s", desc)
	}
}

func TestTextLang(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"[h1]Weapon Station[/h1] A lightweight universal weapon platform for your colony, and it works with the turrets.": "en",
		"[h2]武器基站[/h2]轻量级通用无人武器平台解决方案。支持 Combat Extended。":                                                                "zh",
		"武器ステーションは、ポーンが装備できるものなら何でも取り付けられます。":                                                                             "ja",
		// kanji-heavy Japanese still has kana
		"武器基地設置可能。全遠距離武器対応、手榴弾発射器弓矢含。戦術的価値高機能武器登場可能、陣地防衛以外野外配置可能、電力網切断時内蔵電池駆動継続。破壊時武器落下します。":                   "ja",
		"Лёгкая универсальная оружейная платформа для любых видов оружия.":                                     "ru",
		"폰이 장착할 수 있는 것이라면 무엇이든 무기 스테이션에 장착할 수 있습니다.":                                                           "ko",
		"Une plateforme d'armes universelle et légère : tout ce qu'un pion peut équiper, la station le monte.": "latin",
		"Eine leichte, universelle Waffenplattform: alles, was ein Siedler tragen kann, montiert die Station.": "latin",
		"[img]https://i.imgur.com/x.png[/img] v1.2": "",
	} {
		if got := textLang(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
