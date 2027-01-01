package mcp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/cmds"
)

// readCommands are the commands a read-only call may run (14 §3). Each writes nothing but
// RimArcho's own caches and index. Add one only after reading it.
var readCommands = []string{
	"cache status", "changes", "collection", "config get", "data status", "db status", "def", "describe", "env list",
	"feedback", "files search", "find", "folder list", "guide", "harmony", "history", "identity list", "identity why",
	"lag", "library", "links check", "list", "loadout diff", "loadout export", "loadout log", "log", "looks", "looks show",
	"looks style choices", "looks style list", "mod", "mod-settings", "mod-settings files", "ops", "pack check", "pack list",
	"patches", "pattern", "perf compare", "perf export", "perf list", "perf show", "plan cost", "plan list", "plan versions", "problems", "problems ignored", "rule list",
	"saves list", "saves review", "saves show", "source", "source callers", "source diff", "source game", "source search",
	"status", "subscribe list", "test query", "test session list", "textures cache", "textures status", "translations",
	"uninstall", "why", "workshop state",
}

// writingFlags make a reading command write.
var writingFlags = []string{"--out", "--import", "--set", "--clear", "--delete", "--trim", "--versions"}

// checkReads refuses a command line that is not a known reading command. A client may let a
// read-only tool run without asking, and arguments become words of the command line: the
// ref "record" would turn mod-settings into mod-settings record, which starts the game.
func checkReads(argv []string) error {
	c, rest := cmds.Find(argv)
	if c == nil {
		return nil // not a command; running it says so
	}
	refuse := fmt.Errorf("%q changes something, and this call only reads", c.Name)
	if !slices.Contains(readCommands, c.Name) {
		return refuse
	}
	for _, w := range rest {
		if name, _, _ := strings.Cut(w, "="); slices.Contains(writingFlags, name) {
			return fmt.Errorf("%s %s changes something, and this call only reads", c.Name, name)
		}
	}
	if c.Name == "lag" && !slices.Contains(rest, "--last") || c.Name == "uninstall" && !slices.Contains(rest, "--dry-run") ||
		c.Name == "plan versions" && len(rest) > 1 {
		return refuse
	}
	return nil
}
