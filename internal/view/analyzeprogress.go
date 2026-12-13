package view

import (
	"regexp"
	"strconv"
)

// AnalyzeProgress is a line of `archo analyze`'s progress in the interface language (the
// status bar showed "defs: 1000/1559 files" in a Chinese window). Lines it does not know
// stay as they are.
func AnalyzeProgress(line string) string {
	for _, p := range analyzeLines {
		m := p.re.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		args := make([]any, 0, len(m)-1)
		for _, s := range m[1:] {
			if n, err := strconv.Atoi(s); err == nil {
				args = append(args, n)
			} else {
				args = append(args, s)
			}
		}
		if p.format == "%s" {
			return T(m[1])
		}
		return Tf(p.format, args...)
	}
	return line
}

var analyzeLines = []struct {
	re     *regexp.Regexp
	format string
}{
	{regexp.MustCompile(`^defs: (\d+)/(\d+) files$`), "defs: %d/%d files"},
	{regexp.MustCompile(`^defs: (\d+) files, (\d+) defs from (\d+) active mods$`), "defs: %d files, %d defs from %d active mods"},
	{regexp.MustCompile(`^defs: (\d+) inactive mods indexed \((\d+) cached\)$`), "defs: %d inactive mods indexed (%d cached)"},
	{regexp.MustCompile(`^patches: (\d+) files, (\d+) operations$`), "patches: %d files, %d operations"},
	{regexp.MustCompile(`^patches: (\d+)/(\d+) operations$`), "patches: %d/%d operations"},
	{regexp.MustCompile(`^done: (\d+) failed operations, (\d+) findings, (\S+)$`), "done: %d failed operations, %d findings, %s"},
	// the DLL check (regression 2026-12-11 W2 bug 6: English in a zh status line)
	{regexp.MustCompile(`^api: (\d+) DLLs bound against the game \((\d+) from the cache\), (\d+) mods use what is not there$`), "api: %d DLLs bound against the game (%d from the cache), %d mods use what is not there"},
	{regexp.MustCompile(`^(Indexing Def references)$`), "%s"},
	// the security scan after the analysis (1.1.11 VM round V3, Bug 2: English in a zh window)
	{regexp.MustCompile(`^(Security: reading what the enabled mods can do)$`), "%s"},
	{regexp.MustCompile(`^Security: (\d+) enabled mods not read yet · the next check or scan reads them$`), "Security: %d enabled mods not read yet · the next check or scan reads them"},
}
