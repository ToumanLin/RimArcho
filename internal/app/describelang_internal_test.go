package app

import (
	"strings"
	"testing"
)

func TestWorkshopPageToBBCode(t *testing.T) {
	t.Parallel()
	page := `<html><body><div class="workshopItemTitle">标题</div>
<div class="workshopItemDescription" id="highlightContent"><div class="bb_h1">One</div>Text [not a tag]<br>` +
		`<span class="bb_strike">old</span> <u>u</u> <i>i</i><br>` +
		`<a class="bb_link" href="https://steamcommunity.com/linkfilter/?url=https%3A%2F%2Fexample.invalid%2Fa%3Fb%3D1"><img src="https://i.imgur.com/x.png"></a>` +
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
	want := "[h1]One[/h1]\n[noparse]Text [not a tag][/noparse]\n" +
		"[strike]old[/strike] [u]u[/u] [i]i[/i]\n" +
		"[url=https://example.invalid/a?b=1][img]https://i.imgur.com/x.png[/img][/url]\n" +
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

func TestTextLang(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"[h1]Weapon Station[/h1] A lightweight universal weapon platform.": "en",
		"[h2]武器基站[/h2]轻量级通用无人武器平台解决方案。支持 Combat Extended。":                 "zh",
		"武器ステーションは、ポーンが装備できるものなら何でも取り付けられます。":                              "ja",
		"Лёгкая универсальная оружейная платформа для любых видов оружия.": "ru",
		"폰이 장착할 수 있는 것이라면 무엇이든 무기 스테이션에 장착할 수 있습니다.":                       "ko",
		"[img]https://i.imgur.com/x.png[/img] v1.2":                        "",
	} {
		if got := textLang(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
