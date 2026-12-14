package view

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestRule16AnalyzeProgressInChinese: every progress line of the analysis, the security scan's
// too, reaches a Chinese window's status line in Chinese (16 §7 "Text"; 1.1.11 VM round V3,
// Bug 2: "security: reading what the enabled mods can do" was left in English).
func TestRule16AnalyzeProgressInChinese(t *testing.T) {
	SetLang("zh")
	defer SetLang("en")
	for in, want := range map[string]string{
		"defs: 1000/1559 files":                           "Def 文件 1000/1559",
		"defs: 1559 files, 9000 defs from 12 active mods": "12 个启用的 Mod：1559 个文件，9000 个 Def",
		"done: 0 failed operations, 1 findings, 421ms":    "完成：0 个操作失败，1 个发现，用时 421ms",
		"patches: 3/40 operations":                        "Patch 操作 3/40",
		"Indexing Def references":                         "正在为 Def 引用建索引",
		"api: 2 DLLs bound against the game (1 from the cache), 0 mods use what is not there": "API：检查了 2 个引用游戏的 DLL（1 个来自缓存），0 个 Mod 用到了不存在的东西",
		"Security: reading what the enabled mods can do":                                      "安全检查：正在读取已启用 Mod 能做的事",
		"Security: 3 enabled mods not read yet · the next check or scan reads them":           "安全检查：还有 3 个已启用的 Mod 没读完 · 下次检查或扫描时读取",
		"something new": "something new",
	} {
		if got := AnalyzeProgress(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	// every line the analysis writes is one of them (app/analysis.go's progress calls and the
	// analyzer's own, internal/analyze: its DLL line was left out, regression 2026-12-11 W2 bug 6)
	files, _ := filepath.Glob(filepath.Join("..", "analyze", "*.go"))
	files = append(files, filepath.Join("..", "app", "analysis.go"))
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`progress\((?:fmt\.Sprintf\()?"([^"]+)"`).FindAllStringSubmatch(string(src), -1) {
			line := strings.NewReplacer("%d", "7", "%v", "421ms").Replace(m[1])
			if AnalyzeProgress(line) == line {
				t.Errorf("%s writes %q, which the window leaves in English", filepath.Base(f), m[1])
			}
		}
	}
	SetLang("en")
	if got := AnalyzeProgress("defs: 1000/1559 files"); got != "defs: 1000/1559 files" {
		t.Errorf("english changed: %q", got)
	}
}
