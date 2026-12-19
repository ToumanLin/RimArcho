package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// Git history pins page boundaries and reads comparisons through the host API
// without accepting revision expressions or changing the subscription (11 §1).
func TestRule11GitHistory(t *testing.T) {
	for _, host := range []string{"github", "gitlab"} {
		t.Run(host, func(t *testing.T) {
			a := notesApp(t, time.Now())
			first, last := strings.Repeat("a", 40), strings.Repeat("b", 40)
			rec := subscribe.Record{Kind: "git", URL: "https://" + host + ".com/team/project.git", RefType: "branch", Ref: "feature/a&b", Installed: first}
			original := rec
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					t.Errorf("method %s", r.Method)
				}
				q := r.URL.Query()
				path, key := "/repos/team/project/", "sha"
				if host == "gitlab" {
					path, key = "/projects/team"+"%2F"+"project/repository/", "ref_name"
				}
				if r.URL.EscapedPath() == path+"commits" {
					if q.Get("per_page") != "30" {
						t.Errorf("query %v", q)
					}
					if q.Get("page") == "2" {
						if q.Get(key) != last {
							t.Errorf("anchor %v", q)
						}
						w.Write([]byte("[]"))
						return
					}
					if q.Get(key) != rec.Ref || q.Get("page") != "1" {
						t.Errorf("query %v", q)
					}
					rows := make([]map[string]any, GitHistoryPageSize)
					for i := range rows {
						rows[i] = map[string]any{"sha": last, "commit": map[string]any{"message": "fix", "author": map[string]string{"name": "Ada"}, "committer": map[string]string{"date": "2026-01-01T00:00:00Z"}}}
						if host == "gitlab" {
							rows[i] = map[string]any{"id": last, "message": "fix", "author_name": "Ada", "committed_date": "2026-01-01T00:00:00Z"}
						}
					}
					json.NewEncoder(w).Encode(rows)
					return
				}
				if host == "github" && r.URL.Path == path+"compare/"+first+"..."+last {
					w.Write([]byte(`{"files":[{"filename":"a","status":"added","patch":"+text"}]}`))
				} else if host == "gitlab" && r.URL.EscapedPath() == path+"compare" && q.Get("from") == first && q.Get("to") == last {
					w.Write([]byte(`{"diffs":[{"new_path":"a","new_file":true,"diff":"+text"}]}`))
				} else {
					t.Errorf("unexpected request %v", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			a.GitHubAPI, a.GitLabAPI = srv.URL, srv.URL
			ctx := context.Background()
			p, err := a.gitHistoryPage(ctx, &rec, "", 1)
			if err != nil || p.NextPage != 2 || p.Anchor != last || p.Installed != first || len(p.Entries) != 30 {
				t.Fatalf("page %+v: %v", p, err)
			}
			if v := p.Entries[0]; v.Author != "Ada" || v.Message != "fix" || v.Committed.Year() != 2026 {
				t.Fatal(v)
			}
			end, err := a.gitHistoryPage(ctx, &rec, p.Anchor, p.NextPage)
			if err != nil || end.NextPage != 0 || len(end.Entries) != 0 {
				t.Fatalf("end %+v: %v", end, err)
			}
			d, err := a.gitRevisionDiff(ctx, &rec, first, last)
			if err != nil || len(d.Files) != 1 || d.Files[0].Patch != "+text" || d.Files[0].Status != "added" || d.PossiblyIncomplete {
				t.Fatalf("diff %+v: %v", d, err)
			}
			if _, err := a.gitRevisionDiff(ctx, &rec, "HEAD~1", last); err == nil {
				t.Fatal("accepted revision expression")
			}
			if _, err := a.gitHistoryPage(ctx, &rec, "", 2); err == nil {
				t.Fatal("unanchored page")
			}
			if rec != original {
				t.Fatal("history changed record")
			}
		})
	}
}
