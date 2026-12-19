package app

import (
	"regexp"
	"strings"
)

type gitHubComparison struct {
	Status string
	Files  []struct {
		Filename, Status, Patch string
		Previous                string `json:"previous_filename"`
	}
}

var gitHunk = regexp.MustCompile(`^@@ -([0-9]+(?:,[0-9]+)?) \+([0-9]+(?:,[0-9]+)?) @@`)

// GitHub returns per-file hunks without file headers. Keep context, line
// endings and missing-newline markers attached to their original lines.
func (f *GitFileDiff) reverse() {
	switch f.Status {
	case "added", "copied":
		f.Status, f.PreviousPath = "removed", ""
	case "removed":
		f.Status = "added"
	case "renamed":
		f.Path, f.PreviousPath = f.PreviousPath, f.Path
	}
	lines := strings.Split(f.Patch, "\n")
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "@@ "):
			lines[i] = gitHunk.ReplaceAllString(line, "@@ -$2 +$1 @@")
		case strings.HasPrefix(line, "+"):
			lines[i] = "-" + line[1:]
		case strings.HasPrefix(line, "-"):
			lines[i] = "+" + line[1:]
		}
	}
	f.Patch = strings.Join(lines, "\n")
}
