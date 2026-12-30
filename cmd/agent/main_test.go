package main

import (
	"cmc/internal/deployment"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	dir := t.TempDir()
	invoke := func(args ...string) {
		t.Helper()
		if err := run(args); err != nil {
			t.Fatal(err)
		}
	}
	priv, pub := filepath.Join(dir, "key"), filepath.Join(dir, "pub")
	invoke("keygen", "-private", priv, "-public", pub)
	if run([]string{"keygen", "-private", priv, "-public", pub}) == nil {
		t.Fatal("overwrote key")
	}
	key, _ := os.ReadFile(priv)
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(key)))
	if err != nil {
		t.Fatal(err)
	}
	b, err := deployment.Sign(deployment.Manifest{ID: "v1", Workspace: "test", Sequence: 1, Target: deployment.Target(), Files: map[string][]byte{"managed-settings.json": []byte("{}")}}, ed25519.PrivateKey(raw))
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(dir, "bundle")
	if err := os.WriteFile(bundle, b, 0600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	args := func(command string) []string {
		return []string{command, "-workspace", "test", "-root", root, "-public", pub}
	}
	invoke(append(args("install"), "-bundle", bundle)...)
	invoke(args("verify")...)
	if err := os.Remove(filepath.Join(root, "managed-settings.json")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CMC_DEVICE_TOKEN", "test-device")
	reports := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-device" {
			t.Error("missing token")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/assignment":
			w.Write(b)
		case "POST /api/report":
			var report struct {
				ID, Status, Observed string
				Hashes               map[string]string
				Sequence             int64
			}
			if json.NewDecoder(r.Body).Decode(&report) != nil || report.ID != "v1" || report.Sequence != 1 {
				t.Error("invalid report")
			}
			if report.Status == "drift" && report.Observed != "v1" {
				t.Error("missing observed release")
			}
			if report.Status == "verified" && report.Hashes["managed-settings.json"] != "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a" {
				t.Error("missing observed hash")
			}
			reports <- report.Status
			w.WriteHeader(204)
		default:
			t.Error("unexpected request")
		}
	}))
	defer server.Close()
	invoke(append(args("poll"), "-server", server.URL)...)
	if len(reports) != 2 || <-reports != "drift" || <-reports != "verified" {
		t.Fatal("missing drift or verified")
	}
	invoke(args("uninstall")...)
	journal := filepath.Join(root, ".cmc-journal")
	if err := os.WriteFile(journal, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	err = run(append(args("poll"), "-server", server.URL))
	if !errors.Is(err, deployment.ErrRestore) {
		t.Fatalf("lost recovery failure: %v", err)
	}
	if len(reports) != 1 || <-reports != "restore_failed" {
		t.Fatal("missing recovery failure report")
	}
	if _, err := os.Stat(filepath.Join(root, "managed-settings.json")); !os.IsNotExist(err) {
		t.Fatal("installed despite recovery failure")
	}
}
func TestURL(t *testing.T) {
	for _, u := range []string{"http://example.org", "http://127.0.0.1.example.org", "https://user@host", "https://host?secret=x"} {
		if validServer(u) {
			t.Fatal(u)
		}
	}
}

func TestPollRecoversBeforeNoAssignment(t *testing.T) {
	dir := t.TempDir()
	pub := filepath.Join(dir, "pub")
	if err := run([]string{"keygen", "-private", filepath.Join(dir, "priv"), "-public", pub}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	path := filepath.Join(root, "managed-settings.json")
	if err := os.WriteFile(path, []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".cmc-journal"), []byte(`{"Transaction":"interrupted","Before":{"managed-settings.json":null}}`), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Error("polled before local recovery")
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	t.Setenv("CMC_DEVICE_TOKEN", "test")
	if err := run([]string{"poll", "-root", root, "-workspace", "test", "-public", pub, "-server", server.URL}); err != nil {
		t.Fatal(err)
	}
}

func TestPreviousKeyFlag(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name) }
	for _, name := range []string{"old", "other", "new"} {
		if err := run([]string{"keygen", "-private", path(name + ".key"), "-public", path(name + ".pub")}); err != nil {
			t.Fatal(err)
		}
	}
	release := func(name string, sequence int64) []byte {
		encoded, err := os.ReadFile(path(name + ".key"))
		if err != nil {
			t.Fatal(err)
		}
		key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encoded)))
		if err != nil {
			t.Fatal(err)
		}
		b, err := deployment.Sign(deployment.Manifest{ID: name, Workspace: "test", Sequence: sequence, Target: deployment.Target(), Files: map[string][]byte{"managed-settings.json": []byte("{}")}}, ed25519.PrivateKey(key))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path(name+".json"), b, 0600); err != nil {
			t.Fatal(err)
		}
		return b
	}
	release("old", 1)
	assigned := release("new", 2)
	invoke := func(command, public string, extra ...string) error {
		args := []string{command, "-root", root, "-workspace", "test", "-public", path(public + ".pub")}
		return run(append(args, extra...))
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	previous := []string{"-previous", path("other.pub"), "-previous", path("old.pub")}
	must(invoke("install", "old", "-bundle", path("old.json")))
	if invoke("verify", "new") == nil {
		t.Fatal("verified without the previous key")
	}
	must(invoke("verify", "new", previous...))
	must(invoke("uninstall", "new", previous...))
	must(invoke("install", "old", "-bundle", path("old.json")))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/assignment" {
			w.Write(assigned)
			return
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	t.Setenv("CMC_DEVICE_TOKEN", "test")
	must(invoke("poll", "new", append(previous, "-server", server.URL)...))
	must(invoke("verify", "new"))
}

func TestPollWhileBusy(t *testing.T) {
	root := t.TempDir()
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	ep := deployment.Endpoint{Root: root, Workspace: "test", Public: pub}
	b, err := deployment.Sign(deployment.Manifest{ID: "v1", Workspace: "test", Sequence: 1, Target: deployment.Target(), Files: map[string][]byte{"managed-settings.json": []byte("{}")}}, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := ep.Install(b); err != nil {
		t.Fatal(err)
	}
	// Reconcile calls back about drift with the installation lock held.
	hold := func() (release func()) {
		if err := os.WriteFile(filepath.Join(root, "managed-settings.json"), []byte("edited"), 0644); err != nil {
			t.Fatal(err)
		}
		held, resume, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			_, err := ep.Reconcile(b, func(string) error {
				close(held)
				<-resume
				return nil
			})
			done <- err
		}()
		select {
		case <-held:
		case err := <-done:
			t.Fatalf("did not take the lock: %v", err)
		}
		return func() {
			close(resume)
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	}
	var onAssignment func()
	reports := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/assignment" {
			if onAssignment != nil {
				onAssignment()
			}
			w.Write(b)
			return
		}
		reports++
		w.WriteHeader(204)
	}))
	defer server.Close()
	client := deviceClient{server.URL, "test", server.Client()}
	check := func(stage string) {
		t.Helper()
		if err := client.poll(t.Context(), ep); !errors.Is(err, deployment.ErrBusy) {
			t.Fatalf("%s: expected busy, got %v", stage, err)
		}
		if reports != 0 {
			t.Fatalf("%s: sent a report while busy", stage)
		}
	}

	release := hold()
	check("recovery")
	release()

	// The lock is taken after recovery, before reconciliation.
	onAssignment = func() { release = hold() }
	check("reconciliation")
	release()
}

func TestPollReportsRecoveryFailure(t *testing.T) {
	root := t.TempDir()
	// A directory in place of the lock file fails recovery before any restore.
	if err := os.Mkdir(filepath.Join(root, ".cmc-lock"), 0755); err != nil {
		t.Fatal(err)
	}
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := deployment.Sign(deployment.Manifest{ID: "v1", Workspace: "test", Sequence: 1, Target: deployment.Target(), Files: map[string][]byte{"managed-settings.json": []byte("{}")}}, key)
	if err != nil {
		t.Fatal(err)
	}
	var statuses []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/assignment" {
			w.Write(b)
			return
		}
		var report struct{ Status string }
		if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
			t.Error(err)
		}
		statuses = append(statuses, report.Status)
		w.WriteHeader(204)
	}))
	defer server.Close()
	client := deviceClient{server.URL, "test", server.Client()}
	err = client.poll(t.Context(), deployment.Endpoint{Root: root, Workspace: "test", Public: pub})
	if err == nil || errors.Is(err, deployment.ErrRestore) || errors.Is(err, deployment.ErrBusy) {
		t.Fatalf("expected an ordinary recovery failure, got %v", err)
	}
	if len(statuses) != 1 || statuses[0] != "failed" {
		t.Fatalf("reported %v", statuses)
	}
}
