package control

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"cmc/internal/auth"
	"cmc/internal/storage"
)

func TestComplianceSnapshot(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	d := Document{Fleet: map[string]*Device{
		"a": {Assigned: "one", Observed: "one", Status: "verified", At: now.Add(-15 * time.Minute)},
		"b": {Assigned: "two", Observed: "two", Status: "verified", At: now.Add(-15*time.Minute - time.Nanosecond)},
		"c": {Assigned: "two", Observed: "one", Status: "drift", At: now},
		"d": {Assigned: "two", Observed: "one", Status: "verified", At: now},
		"e": {Assigned: "two", Status: "failed", At: now},
		"f": {Assigned: "two", Status: "restore_failed", At: now},
		"g": {Assigned: "two", Status: "verified", Observed: "two"},
		"h": {Assigned: "two", Status: "verified", Observed: "two", At: now.Add(time.Second)},
		"i": {Assigned: "two", Status: "unknown", Observed: "one", At: now.Add(-time.Hour)},
		"j": {Assigned: "two", Revoked: true},
		"k": {},
	}}
	got, err := d.snapshot(complianceFilters{}, nil, now)
	if err != nil || got.AsOf != now || got.FreshnessSeconds != 900 || got.Verified != 1 || got.Assigned != 9 || got.Counts["pending"] != 4 {
		t.Fatal(got, err)
	}
	want := []string{"verified", "stale", "drift", "pending", "failed", "restore_failed", "pending", "pending", "pending", "revoked", "unassigned"}
	if len(got.Rows) != len(want) {
		t.Fatal(got.Rows)
	}
	for i, row := range got.Rows {
		if row.ID != string(rune('a'+i)) || row.Status != want[i] {
			t.Fatalf("row %d: %+v", i, row)
		}
	}
	if row := got.Rows[8]; row.Observed != "" || !row.At.IsZero() || d.Fleet["i"].Observed != "one" || d.Fleet["i"].At.IsZero() {
		t.Fatal("legacy unknown evidence must be hidden on read and retained in storage")
	}
}

func complianceServer(t *testing.T) *Server {
	t.Helper()
	db, err := storage.Open(t.Context(), filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &Server{Store: db, Workspace: "sample", SigningKey: key, clock: func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }}
}

func TestComplianceReassignment(t *testing.T) {
	s := complianceServer(t)
	ctx := t.Context()
	old := Revision{ID: "old", Target: "linux", Sequence: 1, Rendered: "{}"}
	next := Revision{ID: "next", Target: "linux", Sequence: 2, Rendered: "{}"}
	d := &Document{State: State{Workspace: s.Workspace, Active: &next, History: []Revision{old, next},
		Progress: &Progress{Index: -1, Plan: Plan{Recovery: old.ID, Stages: []Stage{{Devices: []string{"a"}, Minimum: 100, Window: 60}}}}}}
	token, _ := d.enroll("a", "linux")
	dev := d.Fleet["a"]
	dev.Assigned, dev.Observed, dev.Status, dev.At = old.ID, old.ID, "verified", s.now().Add(-time.Hour)
	check := func() {
		t.Helper()
		dev := d.Fleet["a"]
		if dev.Assigned != d.Active.ID || dev.Status != "unknown" || !dev.At.IsZero() || dev.Observed != "" || evidence(*dev, s.now()) != "pending" {
			t.Fatalf("prior evidence survived reassignment: %+v", dev)
		}
		if err := s.Save(ctx, d); err != nil {
			t.Fatal(err)
		}
		request(t, s, token, "report", body{"id": d.Active.ID, "sequence": d.Active.Sequence, "status": "verified", "hashes": hashes(d.Active.files())}, 200)
		var err error
		d, err = s.Load(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if evidence(*d.Fleet["a"], s.now()) != "verified" {
			t.Fatal("new evidence missing")
		}
	}
	if !d.advance(&next, s.now(), "") {
		t.Fatal("assignment failed")
	}
	check()
	d.Fleet["a"].At = s.now().Add(-time.Hour)
	if !s.recoverRelease(d) {
		t.Fatal("recovery failed")
	}
	check()
}

func TestComplianceAccess(t *testing.T) {
	s := complianceServer(t)
	ctx := t.Context()
	now := s.now()
	d := &Document{State: State{Workspace: s.Workspace, History: []Revision{
		{ID: "review", Status: "approved", Target: "linux", YAML: "private", Rollout: json.RawMessage(`{"stages":[{"devices":["a","b"]},{"devices":["c","missing","revoked"]}]}`)},
		{ID: "empty", Status: "approved", Target: "linux"},
		{ID: "automatic", Status: "recovery"},
	}}, Tokens: auth.Tokens{}, Fleet: map[string]*Device{
		"a":       {Target: "linux", Department: "ops", Groups: []string{"pilot"}, Assigned: "review", Observed: "review", Status: "verified", At: now},
		"b":       {Target: "linux", Department: "ops", Groups: []string{"pilot"}, Assigned: "review", Observed: "other", Status: "drift", At: now},
		"c":       {Target: "linux", Department: "sales", Groups: []string{"pilot"}, Assigned: "other", Observed: "other", Status: "verified", At: now},
		"revoked": {Target: "linux", Assigned: "other", Revoked: true},
		"outside": {Target: "linux", Department: "ops", Groups: []string{"pilot"}, Assigned: "review", Status: "unknown", Observed: "private", At: now},
	}}
	d.Record("private", "audit", "private")
	_, admin := d.Tokens.Issue("private", []string{"admin"}, time.Now().Add(time.Hour))
	_, viewer := d.Tokens.Issue("reader", []string{"viewer"}, time.Now().Add(time.Hour))
	if err := s.Save(ctx, d); err != nil {
		t.Fatal(err)
	}
	_, before, err := s.Store.Load(ctx, s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	const path = "reports/compliance"
	request(t, s, "", path, nil, 401)
	request(t, s, viewer, path, nil, 403)
	request(t, s, admin, path, body{}, 405)
	for _, bad := range []string{"other=yes", "platform=bsd", "group=Bad", "department=bad+slug", "revision=unknown", "revision=automatic", "group=", "platform=linux&platform=linux", "group=%zz", "group=pilot;extra"} {
		request(t, s, admin, path+"?"+bad, nil, 400)
	}
	read := func(query string) body {
		t.Helper()
		got := request(t, s, admin, path+query, nil, 200)
		data, err := json.Marshal(got)
		if err != nil || bytes.Contains(data, []byte("private")) || bytes.Contains(data, []byte(admin)) || got["workspace"] != s.Workspace || got["version"] != float64(d.Version) || got["asOf"] != now.Format(time.RFC3339) || got["freshnessSeconds"] != float64(900) {
			t.Fatal("unexpected report metadata or disclosure", err)
		}
		return got
	}
	fleet := read("")
	if row := fleet["rows"].([]any)[3].(body); row["id"] != "outside" || row["observed"] != nil || row["at"] != nil {
		t.Fatal(row)
	}
	cohort := read("?revision=review&platform=linux")
	counts := cohort["counts"].(body)
	if len(cohort["rows"].([]any)) != 5 || counts["missing"] != float64(1) || counts["revoked"] != float64(1) || counts["superseded"] != float64(1) || cohort["assigned"] != float64(2) || cohort["verified"] != float64(1) {
		t.Fatal(cohort)
	}
	selected := read("?revision=review&platform=linux&department=ops&group=pilot")
	if len(selected["rows"].([]any)) != 2 || len(selected["filters"].(body)) != 4 || selected["counts"].(body)["drift"] != float64(1) {
		t.Fatal(selected)
	}
	for _, query := range []string{"?revision=empty", "?revision=review&platform=windows", "?department=ops&group=other"} {
		if got := read(query); len(got["rows"].([]any)) != 0 || got["assigned"] != float64(0) {
			t.Fatal(got)
		}
	}
	_, after, err := s.Store.Load(ctx, s.Workspace)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("report changed stored document", err)
	}
}
