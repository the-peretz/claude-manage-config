package integrations

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReviewedMerge(t *testing.T) {
	id := strings.Repeat("1", 64)
	for _, scenario := range []string{"ok", "late", "wrong-user", "unchanged", "unprotected", "no-review", "stale", "wrong-branch", "changed", "outage"} {
		t.Run(scenario, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer synthetic" {
					t.Error("auth")
				}
				if scenario == "outage" {
					w.WriteHeader(503)
					return
				}
				switch strings.TrimPrefix(r.URL.Path, "/repos/demo/test/") {
				case "pulls/1":
					branch := "main"
					if scenario == "wrong-branch" {
						branch = "dev"
					}
					fmt.Fprintf(w, `{"merged":true,"merged_at":"2026-01-01T12:00:00Z","merge_commit_sha":"merge","base":{"ref":"%s"},"head":{"sha":"head"},"user":{"id":1}}`, branch)
				case "branches/main":
					fmt.Fprintf(w, `{"protected":%v}`, scenario != "unprotected")
				case "pulls/1/files":
					if scenario == "unchanged" {
						fmt.Fprint(w, "[]")
						return
					}
					fmt.Fprint(w, `[{"filename":".cmc/team.sha256","status":"modified","additions":1}]`)
				case "pulls/1/reviews":
					review := "head"
					if scenario == "stale" {
						review = "old"
					}
					if scenario == "no-review" {
						fmt.Fprint(w, "[]")
						return
					}
					submitted := "2026-01-01T11:00:00Z"
					if scenario == "late" {
						submitted = "2026-01-01T14:00:00Z"
					}
					reviewer := 2
					if scenario == "wrong-user" {
						reviewer = 3
					}
					fmt.Fprintf(w, `[{"state":"APPROVED","commit_id":"%s","user":{"id":%d},"submitted_at":"%s"}]`, review, reviewer, submitted)
				case "contents/.cmc/team.sha256":
					if scenario == "changed" && r.URL.Query().Get("ref") == "merge" {
						fmt.Fprint(w, "other")
						return
					}
					fmt.Fprintln(w, id)
				default:
					t.Errorf("unexpected path %v", r.URL)
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			g := GitHub{Repo: "demo/test", Branch: "main", Reviewer: "2", Token: "synthetic", base: srv.URL}
			got, e := g.Verify(context.Background(), "team", 1, id)
			if (e == nil) != (scenario == "ok") || e == nil && got != id {
				t.Fatalf("unexpected result %s %v", got, e)
			}
		})
	}
}
