// Package integrations verifies provider evidence before approval.
package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type GitHub struct {
	Repo, Branch, Reviewer, Token string
	base                          string // tests only
}

var segment = regexp.MustCompile("^[A-Za-z0-9_-][A-Za-z0-9_.-]*$")
var digest = regexp.MustCompile("^[a-f0-9]{64}$")
var unverified = errors.New("unable to confirm reviewed merge")

func (g GitHub) Configured(workspace string) bool {
	reviewer, err := strconv.ParseInt(g.Reviewer, 10, 64)
	owner, repo, _ := strings.Cut(g.Repo, "/")
	return err == nil && reviewer > 0 && segment.MatchString(owner) && segment.MatchString(repo) && segment.MatchString(workspace) && segment.MatchString(g.Branch) && segment.MatchString(g.Reviewer) && g.Token != ""
}

func (g GitHub) Verify(ctx context.Context, workspace string, pr int, id string) (string, error) {
	if !g.Configured(workspace) || pr < 1 || !digest.MatchString(id) {
		return "", unverified
	}
	reviewer, _ := strconv.ParseInt(g.Reviewer, 10, 64)
	if g.base == "" {
		g.base = "https://api.github.com"
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string, out any) bool {
		req, e := http.NewRequestWithContext(ctx, "GET", g.base+"/repos/"+g.Repo+"/"+path, nil)
		if e != nil {
			return false
		}
		req.Header.Set("Authorization", "Bearer "+g.Token)
		req.Header.Set("Accept", "application/vnd.github+json")
		if out == nil {
			req.Header.Set("Accept", "application/vnd.github.raw+json")
		}
		res, e := client.Do(req)
		if e != nil {
			return false
		}
		defer res.Body.Close()
		if res.StatusCode != 200 || strings.Contains(res.Header.Get("Link"), `rel="next"`) {
			return false
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, 2<<20))
		if e != nil || len(b) == 2<<20 {
			return false
		}
		if out == nil {
			return string(b) == id || string(b) == id+"\n"
		}
		return json.Unmarshal(b, out) == nil
	}
	type user struct{ ID int64 }
	var pull struct {
		Merged   bool
		MergedAt time.Time `json:"merged_at"`
		Merge    string    `json:"merge_commit_sha"`
		Head     struct{ SHA string }
		Base     struct{ Ref string }
		User     user
	}
	path := fmt.Sprintf("pulls/%d", pr)
	if !get(path, &pull) || !pull.Merged || pull.Base.Ref != g.Branch || pull.User.ID <= 0 || pull.User.ID == reviewer || pull.MergedAt.IsZero() || pull.Head.SHA == "" || pull.Merge == "" {
		return "", unverified
	}
	var branch struct{ Protected bool }
	if !get("branches/"+g.Branch, &branch) || !branch.Protected {
		return "", unverified
	}
	var files []struct {
		Filename, Status string
		Additions        int
	}
	if !get(path+"/files?per_page=100", &files) {
		return "", unverified
	}
	changed := false
	for _, file := range files {
		if file.Filename == ".cmc/"+workspace+".sha256" && file.Additions > 0 && (file.Status == "added" || file.Status == "modified") {
			changed = true
		}
	}
	if !changed {
		return "", unverified
	}
	var reviews []struct {
		State     string
		User      user
		Commit    string    `json:"commit_id"`
		Submitted time.Time `json:"submitted_at"`
	}
	if !get(path+"/reviews?per_page=100", &reviews) {
		return "", unverified
	}
	approved := false
	for _, v := range reviews {
		if v.User.ID == reviewer && v.State != "COMMENTED" {
			approved = v.State == "APPROVED" && v.Commit == pull.Head.SHA && !v.Submitted.IsZero() && !v.Submitted.After(pull.MergedAt)
		}
	}
	if !approved {
		return "", unverified
	}
	for _, ref := range []string{pull.Head.SHA, pull.Merge} {
		if !get("contents/.cmc/"+workspace+".sha256?ref="+url.QueryEscape(ref), nil) {
			return "", unverified
		}
	}
	return id, nil
}
