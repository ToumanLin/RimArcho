package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

const GitHistoryPageSize = 30

type GitRevision struct {
	SHA, Author, Message string
	Committed            time.Time
}

type GitHistoryPage struct {
	Installed, Anchor string
	Entries           []GitRevision
	NextPage          int // A full page permits another request; the last page may be empty.
}

// LocalGitRevision supplements a remote page without inferring a position
// from a possibly shallow or diverged checkout.
func (a *App) LocalGitRevision(id, sha string) *GitRevision {
	ix, err := a.Index()
	if err != nil {
		return nil
	}
	m := ix.ByID[id]
	if m == nil || ix.ModIsLink(m) {
		return nil
	}
	author, message, committed, ok := subscribe.LocalCommit(ix.ModDir(m), sha)
	if !ok {
		return nil
	}
	return &GitRevision{sha, author, message, committed}
}

type GitFileDiff struct {
	Path, PreviousPath, Status, Patch string
}

type GitRevisionDiff struct {
	Link  string
	Files []GitFileDiff
	// Host limits can omit files or patches, including those for binary files.
	PossiblyIncomplete bool
}

func (a *App) gitSubscription(ref string) (*subscribe.Record, error) {
	ss, err := a.selectSubscriptions([]string{ref})
	if err != nil {
		return nil, err
	}
	r := ss[0].Record
	if r.Kind != "git" {
		return nil, fmt.Errorf("%s is not a Git subscription", ref)
	}
	return r, subscribe.Validate(r.GitURL(), r.RefType, r.Ref)
}

func historyRepo(r *subscribe.Record) (gitRepo, error) {
	g, ok := repoOf(r)
	if !ok {
		return gitRepo{}, fmt.Errorf("Git history requires a GitHub or GitLab subscription")
	}
	for _, part := range strings.Split(g.path, "/") {
		if part == "" || part == "." || part == ".." || url.PathEscape(part) != part || strings.ContainsAny(part, ":@") {
			return gitRepo{}, fmt.Errorf("invalid Git repository path")
		}
	}
	return g, nil
}

// GitHistory reads the tracked ref on page 1. Pass the returned Anchor on
// subsequent pages so an upstream push cannot shift the page boundaries.
func (a *App) GitHistory(ctx context.Context, ref, anchor string, page int) (GitHistoryPage, error) {
	r, err := a.gitSubscription(ref)
	if err != nil {
		return GitHistoryPage{}, err
	}
	return a.gitHistoryPage(ctx, r, anchor, page)
}

func (a *App) gitHistoryPage(ctx context.Context, r *subscribe.Record, anchor string, page int) (GitHistoryPage, error) {
	g, err := historyRepo(r)
	if err != nil {
		return GitHistoryPage{}, err
	}
	if page < 1 || (page > 1 && anchor == "") {
		return GitHistoryPage{}, fmt.Errorf("invalid Git history page or missing anchor")
	}
	start := r.Ref
	if anchor != "" {
		if err := subscribe.Validate(r.GitURL(), "commit", anchor); err != nil {
			return GitHistoryPage{}, err
		}
		start = anchor
	}
	path, key := "/repos/"+g.path+"/commits", "sha"
	if g.host == "gitlab" {
		path, key = "/projects/"+url.PathEscape(g.path)+"/repository/commits", "ref_name"
	}
	q := url.Values{"per_page": {strconv.Itoa(GitHistoryPageSize)}, "page": {strconv.Itoa(page)}}
	if start != "" {
		q.Set(key, start)
	}
	b, _, err := a.gitGetContext(ctx, g.name(), a.gitAPI(g.host)+path+"?"+q.Encode(), "")
	if err != nil {
		return GitHistoryPage{}, err
	}
	var rows []struct {
		SHA, ID, Message string
		Author           string    `json:"author_name"`
		Date             time.Time `json:"committed_date"`
		Commit           struct {
			Message   string
			Author    struct{ Name string }
			Committer struct{ Date time.Time }
		}
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return GitHistoryPage{}, err
	}
	if rows == nil || len(rows) > GitHistoryPageSize {
		return GitHistoryPage{}, fmt.Errorf("unexpected %s commits page", g.name())
	}
	out := GitHistoryPage{Installed: r.Installed, Anchor: anchor}
	for _, v := range rows {
		rev := GitRevision{v.ID, v.Author, v.Message, v.Date}
		if g.host == "github" {
			rev = GitRevision{v.SHA, v.Commit.Author.Name, v.Commit.Message, v.Commit.Committer.Date}
		}
		if err := subscribe.Validate(r.GitURL(), "commit", rev.SHA); err != nil {
			return GitHistoryPage{}, err
		}
		if out.Anchor == "" {
			out.Anchor = rev.SHA
		}
		out.Entries = append(out.Entries, rev)
	}
	if len(rows) == GitHistoryPageSize {
		out.NextPage = page + 1
	}
	return out, nil
}

// GitDiff shows changes from the selected base to the target, including rollbacks.
// Both revisions must be full commit IDs, never arbitrary revision expressions.
func (a *App) GitDiff(ctx context.Context, ref, from, to string) (GitRevisionDiff, error) {
	r, err := a.gitSubscription(ref)
	if err != nil {
		return GitRevisionDiff{}, err
	}
	return a.gitRevisionDiff(ctx, r, from, to)
}

func (a *App) gitRevisionDiff(ctx context.Context, r *subscribe.Record, from, to string) (GitRevisionDiff, error) {
	g, err := historyRepo(r)
	if err != nil {
		return GitRevisionDiff{}, err
	}
	for _, sha := range []string{from, to} {
		if err := subscribe.Validate(r.GitURL(), "commit", sha); err != nil {
			return GitRevisionDiff{}, err
		}
	}
	path := g.comparePath(from, to)
	if g.host == "gitlab" {
		path += "&straight=true"
	}
	b, _, err := a.gitGetContext(ctx, g.name(), a.gitAPI(g.host)+path, "")
	if err != nil {
		return GitRevisionDiff{}, err
	}
	out := GitRevisionDiff{Link: g.web() + "/compare/" + from + ".." + to}
	if g.host == "github" {
		var data gitHubComparison
		if err := json.Unmarshal(b, &data); err != nil {
			return GitRevisionDiff{}, err
		}
		// GitHub compares from the merge base. For a rollback that would
		// compare the target to itself, so invert the forward comparison.
		reverse := data.Status == "behind"
		if reverse {
			b, _, err := a.gitGetContext(ctx, g.name(), a.gitAPI(g.host)+g.comparePath(to, from), "")
			if err != nil {
				return GitRevisionDiff{}, err
			}
			data = gitHubComparison{}
			if err := json.Unmarshal(b, &data); err != nil {
				return GitRevisionDiff{}, err
			}
		}
		if data.Status != "ahead" && !(data.Status == "identical" && !reverse) {
			return GitRevisionDiff{}, fmt.Errorf("GitHub cannot compare these revisions directly: %s", data.Status)
		}
		if data.Files == nil {
			return GitRevisionDiff{}, fmt.Errorf("missing GitHub comparison files")
		}
		out.PossiblyIncomplete = len(data.Files) >= 300
		for _, f := range data.Files {
			file := GitFileDiff{f.Filename, f.Previous, f.Status, f.Patch}
			if reverse {
				file.reverse()
			}
			out.Files = append(out.Files, file)
			out.PossiblyIncomplete = out.PossiblyIncomplete || f.Patch == ""
		}
	} else {
		out.Link = g.web() + "/-/compare/" + from + "..." + to + "?straight=true"
		var data struct {
			Timeout bool `json:"compare_timeout"`
			Diffs   []struct {
				Old     string `json:"old_path"`
				New     string `json:"new_path"`
				Added   bool   `json:"new_file"`
				Deleted bool   `json:"deleted_file"`
				Renamed bool   `json:"renamed_file"`
				Diff    string
			}
		}
		if err := json.Unmarshal(b, &data); err != nil {
			return GitRevisionDiff{}, err
		}
		if data.Diffs == nil {
			return GitRevisionDiff{}, fmt.Errorf("missing GitLab comparison files")
		}
		out.PossiblyIncomplete = data.Timeout
		for _, f := range data.Diffs {
			status := "modified"
			switch {
			case f.Added:
				status = "added"
			case f.Deleted:
				status = "removed"
			case f.Renamed:
				status = "renamed"
			}
			out.Files = append(out.Files, GitFileDiff{f.New, f.Old, status, f.Diff})
			out.PossiblyIncomplete = out.PossiblyIncomplete || f.Diff == ""
		}
	}
	return out, nil
}

// DownloadGitSnapshot installs a separate commit subscription. The original
// worktree, its local edits and its tracking ref are never switched in place.
func (a *App) DownloadGitSnapshot(ref, sha string, dryRun bool) (*SubscribeOp, error) {
	r, err := a.gitSubscription(ref)
	if err != nil {
		return nil, err
	}
	var page []string
	if r.Repo != "" {
		page = append(page, r.URL)
	}
	op, err := a.SubscribeGit(r.GitURL(), "commit", sha, dryRun, page...)
	var existing *existingGitSubscription
	if dryRun || !errors.As(err, &existing) {
		return op, err
	}
	// A previous install may have published the checkout but failed to
	// register or scan it. Never replace a dirty or mismatched checkout.
	rec := existing.record
	if rec.Installed != rec.Ref {
		return nil, err
	}
	if err := subscribe.VerifySnapshot(existing.path, rec.Ref); err != nil {
		return nil, err
	}
	op = &SubscribeOp{Action: "git", Items: []SubscribeItem{{
		Folder: existing.path, Record: rec, To: rec.Ref, Result: "installed",
	}}}
	return a.indexGitSubscription(op, nil)
}
