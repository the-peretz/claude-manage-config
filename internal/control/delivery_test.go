package control

import (
	"cmc/internal/storage"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"path/filepath"
	"testing"
	"time"
)

func TestDelivery(t *testing.T) {
	ctx := context.Background()
	db, e := storage.Open(ctx, filepath.Join(t.TempDir(), "data"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	s := &Server{Store: db, Workspace: "local", SigningKey: key}
	if e = s.Bootstrap(ctx, "owner", "test password"); e != nil {
		t.Fatal(e)
	}
	token := request(t, s, "", "login", body{"username": "owner", "password": "test password"}, 200)["token"].(string)
	call := func(path string, in body) body {
		in["version"] = request(t, s, token, "version", nil, 200)["version"]
		return request(t, s, token, path, in, 200)
	}
	device := call("enroll", body{"id": "a", "target": "linux"})["token"].(string)
	call("enroll", body{"id": "b", "target": "linux"})
	request(t, s, device, "state", nil, 401)
	stage := func(id string) body {
		return body{"devices": []string{id}, "automatic": true, "minSuccess": 100, "windowSeconds": 30}
	}
	draft := call("drafts", body{"target": "linux", "yaml": source, "rollout": body{"stages": []any{stage("a"), stage("b")}}})
	id := draft["candidate"].(body)["id"]
	call("approve", body{"id": id})
	request(t, s, device, "assignment", nil, 200)
	request(t, s, device, "report", body{"id": id, "status": "drift", "observed": "arbitrary", "sequence": 1}, 409)
	report := body{"id": id, "status": "verified", "sequence": 1}
	request(t, s, device, "report", report, 409)
	report["hashes"] = hashes(map[string][]byte{"managed-settings.json": []byte(draft["candidate"].(body)["rendered"].(string))})
	request(t, s, device, "report", report, 200)
	doc, _ := s.Load(ctx)
	if doc.Progress.Index != 0 || doc.Fleet["b"].Assigned != "" {
		t.Fatal("premature promotion")
	}
	now := time.Now().Add(time.Minute)
	s.clock = func() time.Time { return now }
	if !s.evaluate(doc, false) || doc.Progress.Index != 1 || doc.Fleet["b"].Assigned != id {
		t.Fatal("missing promotion")
	}
	doc.Progress.Index = 0
	doc.Progress.Status = "observing"
	doc.revokeDevice("a")
	if _, err := doc.plan(*doc.Active); err == nil {
		t.Fatal("revoked device accepted")
	}
	now = now.Add(time.Minute)
	if !s.evaluate(doc, false) || doc.Progress.Status != "paused" {
		t.Fatal("revoked device counted")
	}
	report["sequence"] = 0
	request(t, s, device, "report", report, 409)
	second := stage("a")
	second["rollbackAt"] = 50
	draft = call("drafts", body{"target": "linux", "yaml": source + "\n", "rollout": body{"stages": []any{second}, "recovery": id}})
	id2 := draft["candidate"].(body)["id"]
	call("approve", body{"id": id2})
	request(t, s, device, "report", body{"id": id2, "sequence": 2, "status": "failed"}, 200)
	doc, _ = s.Load(ctx)
	if doc.Active.Sequence != 3 || doc.Active.Rendered != doc.History[0].Rendered || doc.Fleet["a"].Assigned != doc.Active.ID {
		t.Fatal("missing approved recovery")
	}
}

func TestRolloutThresholds(t *testing.T) {
	now := time.Now()
	s := Server{clock: func() time.Time { return now }}
	d := Document{State: State{Active: &Revision{ID: "rel"}}, Fleet: map[string]*Device{
		"one": {Assigned: "rel", Observed: "rel", At: now, Status: "verified"},
		"two": {Assigned: "rel", Observed: "rel", At: now.Add(-16 * time.Minute), Status: "verified"},
	}}
	st := Stage{Window: 30, Minimum: 100, Devices: []string{"one", "two"}}
	d.Progress = &Progress{Plan: Plan{Stages: []Stage{st}}, Started: now.Add(-time.Hour), Status: "observing"}
	if !s.evaluate(&d, false) || d.Progress.Status != "paused" {
		t.Fatal("stale observation counted")
	}
	d.Fleet["two"].At = now
	if !s.evaluate(&d, false) || d.Progress.Status != "awaiting approval" {
		t.Fatal("manual gate skipped")
	}
	if !s.evaluate(&d, true) || d.Progress.Status != "complete" {
		t.Fatal("manual gate did not complete")
	}
}

func TestRejectUnsafeStage(t *testing.T) {
	d := Document{Fleet: map[string]*Device{"dev": {ID: "dev", Target: "linux"}}}
	for _, raw := range []string{
		`{"stages":[]}`,
		`{"stages":[{"devices":["other"],"minSuccess":50,"windowSeconds":5}]}`,
		`{"stages":[{"devices":["dev","dev"],"minSuccess":50,"windowSeconds":5}]}`,
		`{"stages":[{"devices":["dev"],"minSuccess":50,"windowSeconds":5,"rollbackAt":50}]}`,
		`{"stages":[{"devices":["dev"],"minSuccess":50,"windowSeconds":5,"auto":true}]}`,
	} {
		if _, err := d.plan(Revision{Rollout: []byte(raw), Target: "linux"}); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
