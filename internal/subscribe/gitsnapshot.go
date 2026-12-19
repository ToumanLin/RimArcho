package subscribe

import (
	"fmt"
	"path/filepath"
	"strings"

	git "github.com/go-git/go-git/v5"
)

// VerifySnapshot checks the actual checkout, including untracked Mod files.
func VerifySnapshot(dir, sha string) error {
	repo, err := git.PlainOpen(dir)
	if err != nil {
		return err
	}
	head, err := repo.Head()
	if err != nil {
		return err
	}
	if head.Hash().String() != sha {
		return fmt.Errorf("Git snapshot HEAD changed")
	}
	w, err := repo.Worktree()
	if err != nil {
		return err
	}
	status, err := w.Status()
	if err != nil {
		return err
	}
	for path, s := range status {
		if path == ".rimarcho" || strings.HasPrefix(filepath.ToSlash(path), ".rimarcho/") {
			continue
		}
		if s.Staging != git.Unmodified || s.Worktree != git.Unmodified {
			return fmt.Errorf("Git snapshot has local changes: %s", path)
		}
	}
	return nil
}
