package control

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"cmc/internal/storage"
)

var opening = time.Date(2027, 1, 5, 8, 0, 0, 0, time.UTC)

func twoWindows() *Schedule {
	return &Schedule{Windows: []Window{
		{opening, opening.Add(time.Minute)},
		{opening.Add(time.Hour), opening.Add(time.Hour + time.Minute)},
	}}
}

func TestScheduleBounds(t *testing.T) {
	for offset, want := range map[time.Duration]string{
		-time.Second: "scheduled", 0: "open", time.Minute: "scheduled", time.Hour: "open",
		time.Hour + time.Minute: "expired", 2 * time.Hour: "expired",
	} {
		if got := gate(twoWindows(), opening.Add(offset)); got != want {
			t.Errorf("%v: got %s, want %s", offset, got, want)
		}
	}
	later := opening.Add(time.Second)
	sched := twoWindows()
	sched.NotBefore = &later
	if gate(nil, opening) != "open" || gate(sched, opening) != "scheduled" || gate(sched, later) != "open" || gate(&Schedule{NotBefore: &later}, later) != "open" {
		t.Fatal("start bound")
	}
}

func TestScheduleFreeze(t *testing.T) {
	d := Document{Fleet: map[string]*Device{"A": {Target: "linux"}}}
	freeze := func(schedule any, now time.Time) (Revision, error) {
		raw, err := json.Marshal(body{"stages": []Stage{{Devices: []string{"A"}, Window: 1, Minimum: 100}}, "schedule": schedule})
		if err != nil {
			t.Fatal(err)
		}
		r := Revision{Target: "linux", Rollout: raw}
		err = d.freezeRolloutAt(&r, now)
		return r, err
	}
	r, err := freeze(body{"notBefore": "2027-01-05T10:00:00+02:00"}, opening.Add(-time.Hour))
	if err != nil || !strings.Contains(string(r.Rollout), `"notBefore":"2027-01-05T08:00:00Z"`) {
		t.Fatal(string(r.Rollout), err)
	}
	long := []Window{}
	for i := 0; i < 33; i++ {
		start := opening.Add(time.Duration(i) * time.Minute)
		long = append(long, Window{start, start.Add(time.Minute)})
	}
	w := twoWindows().Windows[0]
	for _, invalid := range []any{
		nil, body{}, body{"notBefore": opening, "windows": nil}, body{"notBefore": opening, "windows": []Window{}}, body{"notBefore": "2027-01-05T10:00:00"}, body{"notBefore": "2027-01-05T10:00:00.123Z"},
		body{"notBefore": "2027-01-05T10:00:00+24:00"}, body{"windows": long}, body{"windows": []Window{w, w}},
		body{"windows": []Window{{w.Start, w.End.Add(-time.Second)}}}, body{"windows": []Window{{w.End, w.Start}}},
		body{"windows": []Window{w}, "notBefore": w.End}, body{"windows": []Window{w}, "extra": true},
	} {
		if _, err := freeze(invalid, opening); err == nil {
			t.Errorf("accepted %v", invalid)
		}
	}
	if _, err := freeze(twoWindows(), opening.Add(2*time.Hour)); err == nil {
		t.Fatal("accepted elapsed schedule")
	}
}

func scheduledPilot() *Document {
	return &Document{
		State: State{Active: &Revision{ID: "release", Target: "linux"}, Progress: &Progress{
			Index: -1, Status: "scheduled", Plan: Plan{Schedule: twoWindows(), Stages: []Stage{{Devices: []string{"A", "B"}, Window: 1, Minimum: 100}}},
		}},
		Fleet: map[string]*Device{"A": {Target: "linux"}, "B": {Target: "linux"}},
	}
}

func TestScheduleDelayedTick(t *testing.T) {
	d := scheduledPilot()
	s := Server{clock: func() time.Time { return opening.Add(time.Hour + time.Minute) }}
	if !s.evaluate(d, false) || d.Progress.Status != "expired" || s.evaluate(d, false) || len(d.Audit) != 1 || d.Fleet["A"].Assigned != "" || d.Fleet["B"].Assigned != "" {
		t.Fatal("delayed wake assigned devices or repeated expiry")
	}
}

func TestScheduleRevokedPilot(t *testing.T) {
	d := scheduledPilot()
	d.Fleet["B"].Revoked = true
	s := Server{clock: func() time.Time { return opening }}
	if !s.evaluate(d, false) || d.Progress.Status != "paused" || d.Progress.BlockedDevice != "B" || d.Fleet["A"].Assigned != "" || d.Fleet["B"].Assigned != "" || s.evaluate(d, true) {
		t.Fatal("revoked pilot did not block the entire cohort")
	}
}

func scheduleDraft(t *testing.T, s *Server, token string, plan Plan) body {
	t.Helper()
	state := request(t, s, token, "drafts", body{"version": request(t, s, token, "version", nil, 200)["version"], "target": "linux", "yaml": source, "rollout": plan}, 200)
	return body{"version": state["version"], "id": state["candidate"].(body)["id"]}
}

func scheduleLoad(t *testing.T, s *Server) *Document {
	t.Helper()
	d, err := s.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestScheduleRestart(t *testing.T) {
	s, token, _ := groupWorkspace(t)
	now := opening.Add(-time.Hour)
	s.clock = func() time.Time { return now }
	in := scheduleDraft(t, s, token, scheduledPilot().Progress.Plan)
	request(t, s, token, "approve", in, 200)
	// Restart after missing the entire first window.
	other := &Server{Store: s.Store, Workspace: s.Workspace, SigningKey: s.SigningKey, clock: s.clock}
	now = opening.Add(time.Minute)
	a, b := scheduleLoad(t, s), scheduleLoad(t, other)
	if a.Active.ID != in["id"] || a.Progress.Index != -1 || a.Fleet["A"].Assigned != "" || s.evaluate(a, false) {
		t.Fatal("assigned before opening")
	}
	now = opening.Add(time.Hour)
	if !s.evaluate(a, false) || !other.evaluate(b, false) {
		t.Fatal("missed second opening")
	}
	if err := s.Save(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(other.Save(t.Context(), b), storage.ErrConflict) {
		t.Fatal("competing assignment committed")
	}
	d := scheduleLoad(t, other)
	if other.evaluate(d, false) || !d.Progress.Started.Equal(now) || d.Fleet["B"].Assigned != d.Active.ID {
		t.Fatal("assignment lost or repeated")
	}
	events := d.notifications(true).Events
	if len(events) != 2 || events[0].Action != "stage assigned" || events[1].Action != "scheduled" {
		t.Fatal(events)
	}
}

func TestScheduleApproval(t *testing.T) {
	s, token, _ := groupWorkspace(t)
	now := opening.Add(-time.Hour)
	s.clock = func() time.Time { return now }
	plan := scheduledPilot().Progress.Plan
	in := scheduleDraft(t, s, token, plan)
	key := s.SigningKey
	s.SigningKey = nil
	request(t, s, token, "approve", in, 422)
	now = opening.Add(2 * time.Hour)
	request(t, s, token, "approve", in, 409)
	s.SigningKey = key
	now = opening.Add(-time.Hour)
	request(t, s, token, "approve", in, 200)
	for _, sched := range []*Schedule{nil, twoWindows()} {
		plan.Schedule = sched
		next := scheduleDraft(t, s, token, plan)
		request(t, s, token, "approve", next, 409)
		next["replaceActiveId"] = "wrong"
		request(t, s, token, "approve", next, 409)
		next["replaceActiveId"] = in["id"]
		request(t, s, token, "approve", next, 200)
		in = next
	}
}

func TestScheduleStageGate(t *testing.T) {
	for _, automatic := range []bool{false, true} {
		s, token, _ := groupWorkspace(t)
		now := opening
		s.clock = func() time.Time { return now }
		plan := Plan{Schedule: twoWindows(), Stages: []Stage{
			{Devices: []string{"A"}, Automatic: automatic, Minimum: 100, Window: 60},
			{Devices: []string{"B"}, Automatic: true, Minimum: 100, Window: 1},
		}}
		in := scheduleDraft(t, s, token, plan)
		request(t, s, token, "approve", in, 200)
		d := scheduleLoad(t, s)
		now = opening.Add(time.Minute)
		a := d.Fleet["A"]
		a.Observed, a.At, a.Status = d.Active.ID, now, "verified"
		if !s.evaluate(d, false) || !d.Progress.Started.Equal(opening) || d.Progress.Index != 0 || d.Fleet["B"].Assigned != "" {
			t.Fatal("lost observation during wait")
		}
		if automatic && (d.Progress.PendingIndex == nil || *d.Progress.PendingIndex != 1) {
			t.Fatal("missing pending stage")
		}
		if err := s.Save(t.Context(), d); err != nil {
			t.Fatal(err)
		}
		in["version"] = d.Version
		request(t, s, token, "advance", in, 409)
		now = opening.Add(time.Hour)
		d = scheduleLoad(t, s)
		if !s.evaluate(d, false) || d.Progress.Status != "paused" || d.Fleet["B"].Assigned != "" {
			t.Fatal("stale report credited")
		}
		d.Fleet["A"].At = now
		if !s.evaluate(d, false) || d.Progress.Status != "awaiting approval" {
			t.Fatal("pause bypassed")
		}
		if err := s.Save(t.Context(), d); err != nil {
			t.Fatal(err)
		}
		in["version"] = d.Version
		request(t, s, token, "advance", in, 200)
		d = scheduleLoad(t, s)
		if d.Fleet["B"].Assigned != d.Active.ID || !d.Progress.Started.Equal(now) {
			t.Fatal("manual assignment failed")
		}
		now = now.Add(time.Minute)
		b := d.Fleet["B"]
		b.Observed, b.At, b.Status = d.Active.ID, now, "verified"
		if !s.evaluate(d, false) || d.Progress.Status != "complete" {
			t.Fatal("delayed final completion")
		}
	}
}

func TestScheduleLateRecovery(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		s, token, editor := groupWorkspace(t)
		now := opening
		s.clock = func() time.Time { return now }
		d := scheduleLoad(t, s)
		pilot, _ := d.enroll("pilot", "linux")
		prior := Revision{ID: strings.Repeat("a", 64), Sequence: 1, Target: "linux", Rendered: "{}"}
		d.History = []Revision{prior}
		if err := s.Save(t.Context(), d); err != nil {
			t.Fatal(err)
		}
		plan := Plan{Schedule: twoWindows(), Recovery: prior.ID, Stages: []Stage{
			{Devices: []string{"pilot"}, Minimum: 100, Rollback: 100, Window: 300},
			{Devices: []string{"B"}, Minimum: 100, Window: 1},
		}}
		in := scheduleDraft(t, s, token, plan)
		state := request(t, s, token, "approve", in, 200)
		now = opening.Add(time.Minute)
		if cancel {
			request(t, s, token, "schedule/cancel", in, 409)
			in["version"] = state["version"]
			request(t, s, editor, "schedule/cancel", in, 403)
			request(t, s, token, "schedule/cancel", body{"id": "other", "version": in["version"]}, 409)
			request(t, s, token, "schedule/cancel", in, 200)
			d = scheduleLoad(t, s)
			if d.Progress.Status != "cancelled" || d.notifications(true).Events[0].Action != "schedule cancelled" {
				t.Fatal("missing cancellation")
			}
		} else {
			now = opening.Add(2 * time.Hour)
			d = scheduleLoad(t, s)
			if !s.evaluate(d, false) || d.Progress.Status != "expired" || d.notifications(true).Events[0].Action != "schedule expired" {
				t.Fatal("missing expiry")
			}
			if err := s.Save(t.Context(), d); err != nil {
				t.Fatal(err)
			}
		}
		if d.Fleet["pilot"].Assigned != in["id"] || d.Fleet["B"].Assigned != "" {
			t.Fatal("stopping expansion changed assignments")
		}
		report := body{"id": in["id"], "observed": prior.ID, "sequence": 2, "status": "drift"}
		key := s.SigningKey
		s.SigningKey = nil
		request(t, s, pilot, "report", report, 200)
		d = scheduleLoad(t, s)
		if d.Active.ID != in["id"] || d.Fleet["B"].Assigned != "" {
			t.Fatal("recovery without key")
		}
		s.SigningKey = key
		request(t, s, pilot, "report", report, 409)
		d = scheduleLoad(t, s)
		if d.Progress.Status != "rolled back" || d.Active.Sequence != 3 || d.Fleet["pilot"].Assigned != d.Active.ID || d.Fleet["B"].Assigned != "" {
			t.Fatal("late drift did not recover exposed devices")
		}
	}
}

func TestScheduleFreshnessAtOpening(t *testing.T) {
	d := scheduledPilot()
	p := d.Progress
	p.Index = 0
	p.Started = opening
	p.Stages = []Stage{
		{Devices: []string{"A"}, Minimum: 100, Automatic: true, Window: 1},
		{Devices: []string{"B"}, Minimum: 100, Window: 1},
	}
	a := d.Fleet["A"]
	boundary := opening.Add(time.Hour)
	a.Assigned, a.Observed, a.Status, a.At = d.Active.ID, d.Active.ID, "verified", boundary.Add(-15*time.Minute-time.Second)
	calls := 0
	s := Server{clock: func() time.Time {
		calls++
		if calls == 1 {
			return boundary.Add(-time.Second)
		}
		return boundary
	}}
	// Just before opening the report is still fresh. Never use that result
	// with the later clock reading that opens the window.
	if s.evaluate(d, false) || calls != 2 || d.Fleet["B"].Assigned != "" {
		t.Fatal("mixed decision times")
	}
	if !s.evaluate(d, false) || p.Status != "paused" || d.Fleet["B"].Assigned != "" || !p.LastEvaluatedAt.Equal(boundary) {
		t.Fatal("stale verification allowed expansion")
	}
}

func TestScheduleCloseDuringReportScan(t *testing.T) {
	for _, manual := range []bool{false, true} {
		d := scheduledPilot()
		p := d.Progress
		p.Index, p.Started, p.Status = 0, opening, "observing"
		p.Stages = []Stage{
			{Devices: []string{"A"}, Minimum: 100, Automatic: !manual, Window: 1},
			{Devices: []string{"B"}, Minimum: 100, Window: 1},
		}
		a := d.Fleet["A"]
		a.Assigned, a.Observed, a.Status, a.At = d.Active.ID, d.Active.ID, "verified", opening
		closing := opening.Add(time.Minute)
		now := closing.Add(-time.Second)
		s := Server{clock: func() time.Time {
			at := now
			now = closing
			return at
		}}
		changed := s.evaluate(d, manual)
		if p.Index != 0 || d.Fleet["B"].Assigned != "" {
			t.Fatal("assigned after close")
		}
		if manual && (changed || p.Status != "observing" || p.PendingIndex != nil) {
			t.Fatal("accepted a manual advance across closing")
		}
		if !manual && (!changed || p.Status != "scheduled" || !p.LastEvaluatedAt.Equal(closing)) {
			t.Fatal("automatic stage did not wait for next window")
		}
	}
}

func TestScheduleFutureEvidence(t *testing.T) {
	d := scheduledPilot()
	p := d.Progress
	p.Index, p.Started, p.Status = 0, opening, "observing"
	p.Stages = []Stage{
		{Devices: []string{"A"}, Minimum: 100, Automatic: true, Window: 1},
		{Devices: []string{"B"}, Minimum: 100, Window: 1},
	}
	now := opening.Add(time.Hour)
	a := d.Fleet["A"]
	a.Assigned, a.Observed, a.Status, a.At = d.Active.ID, d.Active.ID, "verified", now.Add(time.Second)
	s := Server{clock: func() time.Time { return now }}
	if evidence(*a, now) != "pending" || !s.evaluate(d, false) || p.Status != "paused" || d.Fleet["B"].Assigned != "" {
		t.Fatal("future verification incorrectly counted")
	}
}
