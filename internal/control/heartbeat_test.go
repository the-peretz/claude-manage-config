package control

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"cmc/internal/auth"
	"cmc/internal/storage"
)

type duringVerification func()

func (fn duringVerification) Verify(_ context.Context, _ string, _ int, id string) (string, error) {
	fn()
	return id, nil
}

func TestHeartbeatAndReviewVersions(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{Store: db, Workspace: "local"}
	current := Revision{ID: "live", Sequence: 1, Target: "linux", Rendered: "{}"}
	d := &Document{State: State{Workspace: s.Workspace, Version: 1, Mode: "git", Active: &current, History: []Revision{current}, Candidate: &Revision{Mode: "git", ID: "review", Sequence: 2, Target: "linux"}}, Tokens: auth.Tokens{}}
	_, token := d.Tokens.Issue("reviewer", []string{"approver"}, time.Now().Add(time.Hour))
	device, _ := d.enroll("a", "linux")
	d.Progress = &Progress{Plan: Plan{Stages: []Stage{{Devices: []string{"a"}, Window: 300, Minimum: 100}}}, Index: -1}
	d.advance(current.ID, time.Now())
	// Load a snapshot from before SQL generations diverged from review versions.
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Save(ctx, s.Workspace, 0, data); err != nil {
		t.Fatal(err)
	}
	load := func() *Document {
		doc, err := s.Load(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	stale := load()
	report := body{"id": "live", "sequence": 1, "status": "verified", "hashes": hashes(current.files())}
	request(t, s, device, "report", report, 200)
	if load().Version != 1 {
		t.Fatal("routine report invalidated review")
	}
	if err = s.Save(ctx, stale); !errors.Is(err, storage.ErrConflict) {
		t.Fatal("stale document overwrote heartbeat", err)
	}
	approve := body{"version": 1, "id": "review", "pr": 5}
	s.Git = duringVerification(func() {
		request(t, s, device, "report", body{"id": "live", "sequence": 1, "status": "failed"}, 200)
	})
	request(t, s, token, "approve", approve, 409)
	paused := load()
	if paused.Version != 2 || paused.Progress.Status != "paused" {
		t.Fatal("pause did not advance review version")
	}
	approve["version"] = 2
	s.Git = duringVerification(func() { request(t, s, device, "report", report, 200) })
	request(t, s, token, "approve", approve, 200)
	approved := load()
	if approved.Version != 3 || approved.Active.ID != "review" || approved.Fleet["a"].Status != "verified" {
		t.Fatal("approval lost concurrent report")
	}
}
