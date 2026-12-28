package control

import (
	"crypto/ed25519"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"cmc/internal/auth"
	"cmc/internal/storage"
)

func groupWorkspace(t *testing.T) (*Server, string, string) {
	t.Helper()
	db, err := storage.Open(t.Context(), filepath.Join(t.TempDir(), "groups.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: db, Workspace: "groups", SigningKey: key}
	d := &Document{State: State{Workspace: s.Workspace, Mode: "dashboard"}, Tokens: auth.Tokens{}}
	expiry := time.Now().Add(time.Hour)
	_, admin := d.Tokens.Issue("owner", auth.Roles, expiry)
	_, editor := d.Tokens.Issue("editor", []string{"editor"}, expiry)
	d.enroll("A", "linux")
	d.enroll("B", "linux")
	d.enroll("C", "windows")
	d.enroll("old", "linux")
	d.revokeDevice("old")
	if err := s.Save(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	return s, admin, editor
}

func TestGroupMembership(t *testing.T) {
	s, admin, editor := groupWorkspace(t)
	const path = "devices/membership"
	patch := body{"version": 1, "devices": []string{"A", "B"}, "department": "finance", "groups": []string{"pilot", "laptops"}}
	request(t, s, editor, path, patch, 403)
	for _, invalid := range []body{
		{"devices": []string{"A", "unknown"}, "department": "x"},
		{"devices": []string{"old"}, "groups": []string{"test"}},
		{"devices": []string{"A", "A"}, "groups": []string{}},
		{"devices": []string{"A"}},
		{"devices": []string{"A"}, "department": nil, "groups": []string{}},
		{"devices": []string{"A"}, "groups": nil},
		{"devices": []string{"A"}, "department": "Finance"},
		{"devices": []string{"A"}, "groups": []string{"pilot", "pilot"}},
		{"devices": []string{"A"}, "groups": []string{"a b"}},
	} {
		invalid["version"] = 1
		request(t, s, admin, path, invalid, 400)
	}
	state := request(t, s, admin, path, patch, 200)
	if state["version"] != float64(2) || len(state["audit"].([]any)) != 2 {
		t.Fatal("expected one atomic write with two events")
	}
	request(t, s, admin, path, patch, 409)
	request(t, s, admin, path, body{"version": 2, "devices": []string{"A"}, "department": ""}, 200)
	request(t, s, admin, path, body{"version": 3, "devices": []string{"B"}, "groups": []string{}}, 200)
	d, err := s.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	a, b := d.Fleet["A"], d.Fleet["B"]
	if a.Department != "" || !slices.Equal(a.Groups, []string{"laptops", "pilot"}) || b.Department != "finance" || len(b.Groups) != 0 {
		t.Fatal(a, b)
	}
	if len(d.Audit) != 4 {
		t.Fatal(d.Audit)
	}
	for i, event := range d.Audit {
		if event.Action != "membership changed" || event.ID != []string{"A", "B"}[i%2] {
			t.Fatal(event)
		}
	}
}

func TestGroupFreeze(t *testing.T) {
	s, admin, _ := groupWorkspace(t)
	call := func(path string, in body) body {
		t.Helper()
		in["version"] = request(t, s, admin, "version", nil, 200)["version"]
		return request(t, s, admin, path, in, 200)
	}
	call("devices/membership", body{"devices": []string{"A", "B", "C"}, "department": "finance"})
	draft := body{"target": "linux", "yaml": source, "rollout": body{"stages": []body{{"selector": body{"kind": "department", "name": "finance"}, "minSuccess": 100, "windowSeconds": 60}}}}
	check := func(state body, second string) string {
		t.Helper()
		candidate := state["candidate"].(body)
		stage := candidate["rollout"].(body)["stages"].([]any)[0].(body)
		ids := stage["devices"].([]any)
		if len(ids) != 2 || ids[0] != "A" || ids[1] != second || stage["selector"].(body)["name"] != "finance" {
			t.Fatal(stage)
		}
		return candidate["id"].(string)
	}
	id := check(call("drafts", draft), "B")
	call("devices/membership", body{"devices": []string{"B"}, "department": "sales"})
	call("enroll", body{"id": "D", "target": "linux"})
	state := call("devices/membership", body{"devices": []string{"D"}, "department": "finance"})
	if check(state, "B") != id {
		t.Fatal("membership rewrote candidate")
	}
	call("approve", body{"id": id})
	check(call("drafts", draft), "D")
	d, err := s.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if d.Fleet["A"].Assigned != id || d.Fleet["B"].Assigned != id || d.Fleet["C"].Assigned != "" || d.Fleet["D"].Assigned != "" {
		t.Fatal("approval resolved membership again")
	}
}

func TestGroupStageSources(t *testing.T) {
	d := Document{Fleet: map[string]*Device{"a": {Target: "linux", Groups: []string{"pilot"}}}}
	freeze := func(stages ...body) error {
		raw, err := json.Marshal(body{"stages": stages})
		if err != nil {
			t.Fatal(err)
		}
		return d.freezeRollout(&Revision{Target: "linux", Rollout: raw})
	}
	group := body{"kind": "group", "name": "pilot"}
	valid := body{"selector": group, "minSuccess": 100, "windowSeconds": 1}
	if err := freeze(valid); err != nil {
		t.Fatal(err)
	}
	for _, src := range []body{
		{}, {"selector": group, "devices": nil}, {"selector": group, "devices": []string{"a"}},
		{"selector": body{"kind": "group", "name": "empty"}},
		{"selector": body{"kind": "invalid", "name": "pilot"}},
		{"devices": []string{"a"}, "selector": nil},
	} {
		src["minSuccess"], src["windowSeconds"] = 100, 1
		if freeze(src) == nil {
			t.Fatal("accepted invalid stage", src)
		}
	}
	if freeze(valid, body{"devices": []string{"a"}, "minSuccess": 100, "windowSeconds": 1}) == nil {
		t.Fatal("accepted overlap")
	}
}

func TestGroupBlockedStage(t *testing.T) {
	s, admin, _ := groupWorkspace(t)
	ctx := t.Context()
	d, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	d.enroll("D", "linux")
	now := time.Now()
	d.Active = &Revision{ID: "live", Target: "linux"}
	d.Progress = &Progress{Plan: Plan{Stages: []Stage{{Devices: []string{"A"}, Automatic: true, Window: 1, Minimum: 100}, {Devices: []string{"B", "D"}, Minimum: 100, Window: 1}}}, Started: now.Add(-time.Minute), Status: "observing"}
	a := d.Fleet["A"]
	a.Assigned, a.Observed, a.Status, a.At = "live", "live", "verified", now
	if err = s.Save(ctx, d); err != nil {
		t.Fatal(err)
	}
	request(t, s, admin, "revoke-device", body{"version": d.Version, "id": "D"}, 200)
	if !s.evaluate(d, now, false) || s.Save(ctx, d) != storage.ErrConflict {
		t.Fatal("stale assignment was not rejected")
	}
	d, err = s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !s.evaluate(d, now, false) || d.Progress.Status != "paused" || d.Progress.BlockedDevice != "D" || d.Fleet["B"].Assigned != "" || d.Fleet["D"].Assigned != "" || d.Audit[len(d.Audit)-1].Action != "paused" {
		t.Fatal("stage did not pause atomically")
	}
	if s.evaluate(d, now, true) {
		t.Fatal("manual approval bypassed blocked stage")
	}
}
