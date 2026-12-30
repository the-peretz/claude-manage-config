package control

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"cmc/internal/auth"
	"cmc/internal/storage"
)

// rewrite changes the stored bytes without moving the generation.
func rewrite(t *testing.T, path string, change func([]byte) []byte) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var data []byte
	if err = db.QueryRow("SELECT document FROM cmc_workspaces").Scan(&data); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE cmc_workspaces SET document=$1", change(data)); err != nil {
		t.Fatal(err)
	}
}

func TestRefusalWithoutReadingWorkspace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "access.db")
	db, err := storage.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{Store: db, Workspace: "access"}
	if err := s.Bootstrap(t.Context(), "owner", password); err != nil {
		t.Fatal(err)
	}
	// An instance that has not saved anything builds its index from one read.
	reader := &Server{Store: db, Workspace: "access"}
	token := request(t, s, "", "login", credentials, 200)["token"].(string)
	request(t, reader, "unknown", "state", nil, 401)
	var original []byte
	rewrite(t, path, func(data []byte) []byte { original = data; return []byte("unreadable") })
	for _, instance := range []*Server{s, reader} {
		for _, route := range []string{"state", "version", "package"} {
			if out := request(t, instance, "unknown", route, nil, 401); out["error"] != "invalid credentials" {
				t.Fatal(out)
			}
		}
		request(t, instance, "", "state", nil, 401)
		for _, route := range []string{"assignment", "report"} {
			if out := request(t, instance, token, route, body{}, 401); out["error"] != "unknown device" {
				t.Fatal(out)
			}
		}
		request(t, instance, "", "sso/providers", nil, 200)
		if out := request(t, instance, "", "login", body{"username": "owner", "password": "wrong"}, 401); out["error"] != "invalid credentials" {
			t.Fatal(out)
		}
		// A known credential is always checked against the workspace itself.
		request(t, instance, token, "state", nil, 500)
	}
	rewrite(t, path, func([]byte) []byte { return original })

	// Changes made by one instance are seen by the other.
	added := request(t, s, "", "login", credentials, 200)["token"].(string)
	request(t, reader, added, "state", nil, 200)
	request(t, s, added, "logout", body{}, 200)
	request(t, reader, added, "state", nil, 401)
	device := request(t, s, token, "enroll", body{"version": request(t, s, token, "version", nil, 200)["version"], "id": "a", "target": "linux"}, 200)["token"].(string)
	req := httptest.NewRequest("GET", "/api/assignment", nil)
	req.Header.Set("Authorization", "Bearer "+device)
	w := httptest.NewRecorder()
	reader.ServeHTTP(w, req)
	if w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
}

func TestExpiredSessionRefused(t *testing.T) {
	db, err := storage.Open(t.Context(), filepath.Join(t.TempDir(), "expired.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{Store: db, Workspace: "expired"}
	d := &Document{State: State{Workspace: s.Workspace}, Tokens: auth.Tokens{}}
	_, token := d.Tokens.Issue("owner", auth.Roles, time.Now().Add(-time.Second))
	if err := s.Save(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	request(t, s, token, "state", nil, 401)
}

func TestDraftListDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drafts.db")
	db, err := storage.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{Store: db, Workspace: "drafts"}
	current := Revision{ID: "live", Sequence: 1, Target: "linux", Rendered: "{}"}
	d := &Document{State: State{Workspace: s.Workspace, Active: &current, History: []Revision{current}}}
	device, _ := d.enroll("a", "linux")
	d.Fleet["a"].Assigned = current.ID
	if err := s.Save(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	// Earlier versions stored every submitted draft.
	rewrite(t, path, func(data []byte) []byte {
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		drafts, err := json.Marshal([]Revision{current})
		if err != nil {
			t.Fatal(err)
		}
		doc["Drafts"] = drafts
		data, err = json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return data
	})
	request(t, s, device, "report", body{"id": "live", "sequence": 1, "status": "verified", "hashes": hashes(current.files())}, 200)
	_, stored, err := db.Load(t.Context(), s.Workspace)
	if err != nil || bytes.Contains(stored, []byte(`"Drafts"`)) {
		t.Fatal("draft list kept", err)
	}
}
