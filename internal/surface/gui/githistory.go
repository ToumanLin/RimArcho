//go:build windows || cgo

package gui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

type GitTimelinePage struct {
	app.GitHistoryPage
	app.GitCopies
	CurrentRow *app.GitRevision
}

func (s *API) GitTimeline(ref, anchor string, page int) (GitTimelinePage, error) {
	var out GitTimelinePage
	r, err := s.detachedReader()
	if err != nil {
		return out, err
	}
	defer r.Close()
	out.GitCopies, err = r.GitCopies(ref)
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out.GitHistoryPage, err = r.GitHistory(ctx, ref, anchor, page)
	if err == nil && page == 1 && out.Installed != "" && !slices.ContainsFunc(out.Entries, func(row app.GitRevision) bool {
		return strings.EqualFold(row.SHA, out.Installed)
	}) {
		out.CurrentRow = r.LocalGitRevision(out.SourceID, out.Installed)
	}
	return out, err
}

func (s *API) GitDiff(ref, from, to string) (app.GitRevisionDiff, error) {
	r, err := s.detachedReader()
	if err != nil {
		return app.GitRevisionDiff{}, err
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	return r.GitDiff(ctx, ref, from, to)
}

// SaveGitCopy never checks out over an existing copy. Switching is a
// separate, confirmed workspace edit of an already installed snapshot.
func (s *API) SaveGitCopy(ref, sha string, expected app.GitCopies, change bool) (string, error) {
	if change {
		release, err := s.lockEdit()
		if err != nil {
			return "", err
		}
		defer release()
		return s.text(sha, s.a.SwitchGitSnapshot(ref, sha, expected))
	}
	a, done, err := s.actionSession(false)
	if err != nil {
		return "", err
	}
	defer done()
	current, err := a.GitCopies(ref)
	if err != nil {
		return "", err
	}
	if current.SourceID != expected.SourceID || current.Env != expected.Env {
		return "", fmt.Errorf("Git source changed; refresh history")
	}
	op, err := a.DownloadGitSnapshot(ref, sha, false)
	s.mu.Lock()
	s.board = nil
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	return op.Items[0].Ref, nil
}
