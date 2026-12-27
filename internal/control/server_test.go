package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"cmc/internal/storage"
)

const source = "apiVersion: v1\nname: draft\ntargets: [linux]\npermissions: {ask: [example]}\n"

type body = map[string]any

func request(t *testing.T, s *Server, token, path string, in body, want int) body {
	t.Helper()
	data, _ := json.Marshal(in)
	method := "POST"
	if in == nil {
		method = "GET"
	}
	req := httptest.NewRequest(method, "/api/"+path, bytes.NewReader(data))
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s: got %d want %d: %s", path, w.Code, want, w.Body)
	}
	var out body
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

type verifier string

func (v verifier) Verify(ctx context.Context, workspace string, pr int, id string) (string, error) {
	return string(v), nil
}

func TestWorkflow(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	setup := func(name string) *Server {
		s := &Server{Store: db, Workspace: name}
		if err := s.Bootstrap(ctx, "owner", "a passphrase"); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s, other := setup("a"), setup("b")
	request(t, s, "", "state", nil, 401)
	request(t, s, "", "version", nil, 401)
	request(t, s, "", "login", body{"username": "owner", "password": "bad"}, 401)
	token := request(t, s, "", "login", body{"username": "owner", "password": "a passphrase"}, 200)["token"].(string)
	request(t, other, token, "state", nil, 401)
	call := func(path string, in body, want int) body { return request(t, s, token, path, in, want) }
	state := call("state", nil, 200)
	if version := call("version", nil, 200); len(version) != 1 || version["version"] != state["version"] {
		t.Fatal("expected only current workspace version", version)
	}
	call("tokens", body{"version": state["version"], "roles": []string{"owner"}}, 400)
	svc := call("tokens", body{"version": state["version"], "roles": []string{"viewer"}}, 200)
	viewer := svc["token"].(string)
	state = request(t, s, viewer, "state", nil, 200)
	for _, event := range state["audit"].([]any) {
		row := event.(body)
		if row["actor"] != "redacted" || row["id"] != nil {
			t.Fatal("viewer received identifying audit data")
		}
	}
	// Reading state must leave the session intact.
	request(t, s, viewer, "state", nil, 200)
	if call("state", nil, 200)["audit"].([]any)[0].(body)["actor"] != "owner" {
		t.Fatal("owner audit changed")
	}
	request(t, s, viewer, "drafts", body{"version": state["version"], "yaml": source, "target": "linux"}, 403)
	request(t, s, viewer, "settings", body{"version": state["version"], "mode": "git"}, 403)
	request(t, s, viewer, "approve", body{"version": state["version"], "id": "none"}, 403)
	wire, _ := json.Marshal(state)
	for _, secret := range []string{viewer, token, "a passphrase", "Accounts", "Tokens", "Password"} {
		if bytes.Contains(wire, []byte(secret)) {
			t.Fatal("private data exposed")
		}
	}
	_, stored, err := db.Load(ctx, "a")
	if err != nil || bytes.Contains(stored, []byte(token)) || bytes.Contains(stored, []byte(viewer)) || bytes.Contains(stored, []byte("a passphrase")) {
		t.Fatal("credential storage", err)
	}
	call("revoke", body{"version": state["version"], "id": svc["id"]}, 200)
	request(t, s, viewer, "state", nil, 401)
	state = call("state", nil, 200)
	draft := body{"version": state["version"], "yaml": source, "target": "linux"}
	call("drafts", body{"version": state["version"], "yaml": source, "target": "macos"}, 400)
	call("drafts", body{"version": state["version"], "yaml": "broken", "target": "linux"}, 400)
	first := call("drafts", draft, 200)
	call("drafts", draft, 409)
	draft["version"] = first["version"]
	next := call("drafts", draft, 200)
	id := first["candidate"].(body)["id"]
	call("approve", body{"version": next["version"], "id": id}, 409)
	git := call("settings", body{"version": next["version"], "mode": "git"}, 200)
	if git["candidate"] != nil {
		t.Fatal("mode change retained candidate")
	}
	draft["version"] = git["version"]
	state = call("drafts", draft, 200)
	id = state["candidate"].(body)["id"]
	approve := body{"id": id, "version": state["version"], "pr": 1}
	call("approve", approve, 403)
	s.Git = verifier("different")
	call("approve", approve, 403)
	s.Git = verifier(id.(string))
	state = call("approve", approve, 200)
	approve["version"] = state["version"]
	call("approve", approve, 409)
	state = call("settings", body{"version": state["version"], "mode": "dashboard"}, 200)
	draft["version"] = state["version"]
	state = call("drafts", draft, 200)
	s.PrepareRelease = func(context.Context, *Document, Revision) error { return errors.New("unavailable") }
	call("approve", body{"version": state["version"], "id": state["candidate"].(body)["id"]}, 422)
	s.PrepareRelease = nil
	state = call("approve", body{"version": state["version"], "id": state["candidate"].(body)["id"]}, 200)
	if len(state["history"].([]any)) != 2 || state["active"].(body)["id"] == id {
		t.Fatal("lost release history")
	}
	call("accounts", body{"version": state["version"], "username": "review", "password": "review password", "roles": []string{"approver"}}, 200)
	review := request(t, s, "", "login", body{"username": "review", "password": "review password"}, 200)["token"].(string)
	state = request(t, s, review, "state", nil, 200)
	draft["version"] = state["version"]
	request(t, s, review, "drafts", draft, 403)
	request(t, s, review, "logout", body{}, 200)
	request(t, s, review, "state", nil, 401)
	call("logout", body{}, 200)
	call("state", nil, 401)
}
