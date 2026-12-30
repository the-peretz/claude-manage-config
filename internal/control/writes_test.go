package control

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cmc/internal/auth"
	"cmc/internal/storage"
)

// send is safe to use from goroutines, unlike request.
func send(s *Server, token, path string, in body) (int, body) {
	data, _ := json.Marshal(in)
	method := "POST"
	if in == nil {
		method = "GET"
	}
	req := httptest.NewRequest(method, "/api/"+path, bytes.NewReader(data))
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	var out body
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

const password = "a passphrase"

var credentials = body{"username": "owner", "password": password}

type writeFixture struct {
	db            *storage.Store
	s, other      *Server
	owner, device string
	report        body
}

// newWrites shares one workspace between two server instances. It has a release
// assigned to one device and enough history to make loading it take a moment.
func newWrites(t *testing.T) writeFixture {
	t.Helper()
	db, err := storage.Open(t.Context(), filepath.Join(t.TempDir(), "writes.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	f := writeFixture{db: db, s: &Server{Store: db, Workspace: "writes", SigningKey: key}, other: &Server{Store: db, Workspace: "writes", SigningKey: key}}
	account, err := auth.Local(password, auth.Roles)
	if err != nil {
		t.Fatal(err)
	}
	d := &Document{State: State{Workspace: "writes", Mode: "dashboard"}, Accounts: map[string]auth.Account{"owner": account}, Tokens: auth.Tokens{}}
	for i := 1; i <= 100; i++ {
		d.History = append(d.History, Revision{ID: fmt.Sprintf("%064x", i), Sequence: int64(i), Target: "linux", Rendered: "{}", YAML: strings.Repeat("x", 1024)})
	}
	current := d.History[len(d.History)-1]
	d.Active = &current
	_, f.owner = d.Tokens.Issue("owner", auth.Roles, time.Now().Add(time.Hour))
	f.device, _ = d.enroll("a", "linux")
	d.Fleet["a"].Assigned = current.ID
	if err := f.s.Save(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	f.report = body{"id": current.ID, "sequence": current.Sequence, "status": "verified", "hashes": hashes(current.files())}
	return f
}

func (f writeFixture) load(t *testing.T) *Document {
	t.Helper()
	d, err := f.s.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// heartbeat stores a report through the second instance.
func (f writeFixture) heartbeat(t *testing.T) {
	if code, out := send(f.other, f.device, "report", f.report); code != 200 {
		t.Error("report", code, out)
	}
}

// draft returns an approval request for a new candidate.
func (f writeFixture) draft(t *testing.T) body {
	t.Helper()
	code, out := send(f.other, f.owner, "drafts", body{"version": f.load(t).Version, "yaml": source, "target": "linux"})
	if code != 200 {
		t.Fatal(code, out)
	}
	return body{"version": out["version"], "id": out["candidate"].(body)["id"]}
}

func count(d *Document, action string) (n int) {
	for _, event := range d.Audit {
		if event.Action == action {
			n++
		}
	}
	return n
}

func TestWritesDuringReports(t *testing.T) {
	f := newWrites(t)
	done := make(chan struct{})
	var reports sync.WaitGroup
	var sent atomic.Int64
	for range 4 {
		reports.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				if code, out := send(f.s, f.device, "report", f.report); code != 200 {
					t.Error("report", code, out)
					return
				}
				sent.Add(1)
			}
		})
	}
	defer reports.Wait()
	defer close(done)
	f.s.Git = duringVerification(func() {})
	expect := func(path, token string, in body) body {
		t.Helper()
		code, out := send(f.s, token, path, in)
		if code != 200 {
			t.Fatal(path, code, out)
		}
		return out
	}
	version := func() any { return expect("version", f.owner, nil)["version"] }
	for _, mode := range []string{"git", "dashboard", "git", "dashboard"} {
		session := expect("login", "", credentials)["token"].(string)
		expect("logout", session, body{})
		expect("settings", f.owner, body{"version": version(), "mode": mode})
		out := expect("drafts", f.owner, body{"version": version(), "yaml": source, "target": "linux"})
		approve := body{"version": out["version"], "id": out["candidate"].(body)["id"]}
		if mode == "git" {
			approve["pr"] = 1
		}
		release := expect("approve", f.owner, approve)["active"].(body)
		// Without a rollout the device keeps its earlier assignment.
		if release["id"] != approve["id"] {
			t.Fatal("wrong release")
		}
	}
	if sent.Load() == 0 {
		t.Fatal("no reports ran alongside the writes")
	}
}

func TestWritesRetryAcrossInstances(t *testing.T) {
	f := newWrites(t)
	var attempts int
	interfere := func(times int) {
		attempts = 0
		f.s.afterLoad = func() {
			if attempts++; attempts <= times {
				f.heartbeat(t)
			}
		}
	}
	expect := func(want int, path, token string, in body) body {
		t.Helper()
		interfere(1)
		code, out := send(f.s, token, path, in)
		if code != want || attempts != 2 {
			t.Fatal(path, code, out, attempts)
		}
		return out
	}
	sessions := len(f.load(t).Tokens)
	session := expect(200, "login", "", credentials)["token"].(string)
	if d := f.load(t); len(d.Tokens) != sessions+1 || count(d, "login") != 1 {
		t.Fatal("retry issued more than one session")
	}
	expect(200, "logout", session, body{})
	if d := f.load(t); len(d.Tokens) != sessions || count(d, "logout") != 1 {
		t.Fatal("logout lost or repeated")
	}
	expect(200, "settings", f.owner, body{"version": f.load(t).Version, "mode": "git"})
	expect(200, "report", f.device, f.report)

	var verified, prepared int
	f.s.Git = duringVerification(func() { verified++ })
	f.s.PrepareRelease = func(context.Context, *Document, Revision) error { prepared++; return nil }
	approve := f.draft(t)
	approve["pr"] = 1
	before := count(f.load(t), "approve")
	expect(200, "approve", f.owner, approve)
	if d := f.load(t); verified != 1 || prepared != 2 || count(d, "approve") != before+1 || d.Active.ID != approve["id"] {
		t.Fatal("approval retry", verified, prepared)
	}

	// Retries are bounded.
	version := f.load(t).Version
	interfere(saveAttempts + 1)
	code, _ := send(f.s, f.owner, "settings", body{"version": version, "mode": "dashboard"})
	if code != 409 || attempts != saveAttempts || f.load(t).Mode != "git" {
		t.Fatal(code, attempts)
	}

	// A review change from another instance still conflicts.
	attempts = 0
	f.s.afterLoad = func() {
		if attempts++; attempts == 1 {
			send(f.other, f.owner, "settings", body{"version": version, "mode": "dashboard"})
		}
	}
	code, out := send(f.s, f.owner, "enroll", body{"version": version, "id": "b", "target": "linux"})
	if code != 409 || out["error"] != "workspace changed, reload before submitting" || f.load(t).Fleet["b"] != nil {
		t.Fatal(code, out)
	}
}

func TestLoginRechecksAccount(t *testing.T) {
	f := newWrites(t)
	code, out := send(f.s, f.owner, "accounts", body{"version": 1, "username": "review", "password": password, "roles": []string{"approver"}})
	if code != 200 {
		t.Fatal(code, out)
	}
	login := body{"username": "review", "password": password}
	change := func(path string, roles []string) {
		f.s.beforeWrite = func() {
			f.s.beforeWrite = nil
			code, out := send(f.other, f.owner, path, body{"version": f.load(t).Version, "username": "review", "roles": roles})
			if code != 200 {
				t.Error(code, out)
			}
		}
	}
	change("accounts/roles", []string{"viewer"})
	code, out = send(f.s, "", "login", login)
	if code != 200 {
		t.Fatal(code, out)
	}
	if _, state := send(f.s, out["token"].(string), "state", nil); fmt.Sprint(state["roles"]) != "[viewer]" {
		t.Fatal("session used the earlier roles", state["roles"])
	}
	change("accounts/roles", []string{})
	if code, out = send(f.s, "", "login", login); code != 401 {
		t.Fatal("disabled account signed in", code, out)
	}
	if code, out = send(f.other, f.owner, "accounts/roles", body{"version": f.load(t).Version, "username": "review", "roles": []string{"viewer"}}); code != 200 {
		t.Fatal(code, out)
	}
	f.s.beforeWrite = func() {
		d := f.load(t)
		replaced, err := auth.Local("another passphrase", []string{"viewer"})
		if err != nil {
			t.Fatal(err)
		}
		d.Accounts["review"] = replaced
		if err := f.other.Save(t.Context(), d); err != nil {
			t.Fatal(err)
		}
	}
	if code, out = send(f.s, "", "login", login); code != 401 {
		t.Fatal("replaced password accepted", code, out)
	}
}

func TestApprovalRechecksCredential(t *testing.T) {
	f := newWrites(t)
	if code, out := send(f.s, f.owner, "settings", body{"version": 1, "mode": "git"}); code != 200 {
		t.Fatal(code, out)
	}
	approve := f.draft(t)
	approve["pr"] = 1
	f.s.Git = duringVerification(func() {
		if code, out := send(f.other, f.owner, "logout", body{}); code != 200 {
			t.Error(code, out)
		}
	})
	if code, out := send(f.s, f.owner, "approve", approve); code != http.StatusUnauthorized {
		t.Fatal("revoked session approved", code, out)
	}
}

// A request body that never finishes must not delay other writes.
func TestSlowRequestBody(t *testing.T) {
	f := newWrites(t)
	slow := &slowBody{reading: make(chan struct{}), data: make(chan string)}
	req := httptest.NewRequest("POST", "/api/settings", slow)
	req.Header.Set("Authorization", "Bearer "+f.owner)
	w := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() { defer close(finished); f.s.ServeHTTP(w, req) }()
	<-slow.reading
	f.heartbeat(t)
	if code, out := send(f.s, f.owner, "settings", body{"version": 1, "mode": "git"}); code != 200 {
		t.Fatal(code, out)
	}
	slow.data <- `{"version":2,"mode":"dashboard"}`
	<-finished
	// The version is checked against the workspace as it is after receipt.
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
}

type slowBody struct {
	reading chan struct{}
	data    chan string
	rest    *strings.Reader
}

func (b *slowBody) Read(p []byte) (int, error) {
	if b.rest == nil {
		close(b.reading)
		b.rest = strings.NewReader(<-b.data)
	}
	return b.rest.Read(p)
}

func TestAccountPasswordHashedOutsideWriteLock(t *testing.T) {
	f := newWrites(t)
	var hashed int
	real := localAccount
	t.Cleanup(func() { localAccount = real })
	localAccount = func(secret string, roles []string) (auth.Account, error) {
		hashed++
		if !f.s.writes.TryLock() {
			t.Error("hashed under the write lock")
		} else {
			f.s.writes.Unlock()
		}
		return real(secret, roles)
	}
	account := func(username, secret string, version int) body {
		return body{"version": version, "username": username, "password": secret, "roles": []string{"viewer"}}
	}
	if code, out := send(f.s, f.owner, "accounts", account("review", password, 1)); code != 200 || hashed != 1 {
		t.Fatal(code, out, hashed)
	}
	code, out := send(f.s, "", "login", body{"username": "review", "password": password})
	if code != 200 {
		t.Fatal(code, out)
	}
	hashed = 0
	version := int(f.load(t).Version)
	if code, out := send(f.s, out["token"].(string), "accounts", account("other", password, version)); code != 403 || hashed != 0 {
		t.Fatal("caller without the role", code, out, hashed)
	}
	long := strings.Repeat("x", 73)
	for _, c := range []struct {
		code    int
		message string
		in      body
	}{
		{409, "workspace changed, reload before submitting", account("", "", 1)},
		{400, "username and password required", account("service/x", password, version)},
		{409, "account exists", account("review", long, version)},
		{400, "invalid password", account("other", long, version)},
	} {
		if code, out := send(f.s, f.owner, "accounts", c.in); code != c.code || out["error"] != c.message {
			t.Fatal(c.message, code, out)
		}
	}
}

// Waiting for a retry must neither hold the write lock nor outlast the context.
func TestRetryWait(t *testing.T) {
	f := newWrites(t)
	ctx, cancel := context.WithCancel(t.Context())
	var runs int
	err := f.s.update(ctx, func(d *Document) {
		runs++
		d.conflicted = true
		cancel()
	})
	if err != nil || runs != 1 {
		t.Fatal(err, runs)
	}
	if !f.s.writes.TryLock() {
		t.Fatal("write lock still held")
	}
	f.s.writes.Unlock()
}
