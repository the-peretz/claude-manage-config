package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"cmc/internal/integrations"
	"cmc/internal/storage"
)

func TestAlertCommit(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	target, err := integrations.NewDestination("webhook", "operations", "https://example.org/private-url?key=private-query", "private-token")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: db, Workspace: "test", NotificationLabel: "operations", Destinations: map[string]*integrations.Destination{"ops": target}, clock: func() time.Time { return now }}
	if err = s.Bootstrap(ctx, "owner", "a passphrase"); err != nil {
		t.Fatal(err)
	}
	owner := request(t, s, "", "login", body{"username": "owner", "password": "a passphrase"}, 200)["token"].(string)
	const path = "notification-routes"
	call := func(in body, want int) body { return request(t, s, owner, path, in, want) }
	get := func() *Document {
		d, e := s.Load(ctx)
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	save := func(d *Document) {
		if e := s.Save(ctx, d); e != nil {
			t.Fatal(e)
		}
	}
	appendEvent := func(d *Document) { d.Audit = append(d.Audit, Event{now, "private-actor", "paused", "private-device"}) }
	pending := func(want int) {
		t.Helper()
		out := call(nil, 200)
		profiles := out["profiles"].([]any)
		if len(profiles) != 1 || profiles[0].(body)["pending"] != float64(want) {
			t.Fatal(out)
		}
		wire, _ := json.Marshal(out)
		if bytes.Contains(wire, []byte("private-")) {
			t.Fatal("leaked private data")
		}
	}
	viewer := request(t, s, owner, "tokens", body{"version": get().Version, "roles": []string{"viewer"}}, 200)["token"].(string)
	request(t, s, viewer, path, nil, 403)
	request(t, s, viewer, path, body{"version": get().Version, "routes": []any{}}, 403)
	d := get()
	appendEvent(d)
	save(d)
	pending(0)
	route := body{"profile": "ops", "actions": []string{"paused", "scheduled"}}
	routes := []any{route}
	for _, invalid := range []any{nil, []any{route, route}, []any{body{"profile": "missing", "actions": []string{"paused"}}}, []any{body{"profile": "ops", "actions": []string{"login"}}}, []any{body{"profile": "ops", "actions": []string{"paused", "paused"}}}} {
		call(body{"version": d.Version, "routes": invalid}, 400)
	}
	call(body{"version": d.Version, "routes": routes}, 200)
	call(body{"version": d.Version, "routes": routes}, 409)
	pending(0)
	stale := get()
	request(t, s, owner, "integrations", body{"version": stale.Version, "integrations": body{}}, 200)
	appendEvent(stale)
	if err = s.Save(ctx, stale); !errors.Is(err, storage.ErrConflict) {
		t.Fatal(err)
	}
	pending(0)
	d = get()
	d.Record("owner", "unrelated", "")
	first := int64(len(d.Audit) + 1)
	for range 51 {
		appendEvent(d)
	}
	save(d)
	pending(51)
	job, err := db.ClaimAlert(ctx, s.Workspace, now.Unix())
	if err != nil || job == nil || job.Seq != first {
		t.Fatal(job, err)
	}
	call(body{"version": d.Version, "routes": []any{}}, 200)
	call(body{"version": get().Version, "routes": routes}, 200)
	pending(0)
	if db.OwnsAlert(ctx, s.Workspace, job, now.Unix()) || s.deliverAlert(ctx) {
		t.Fatal("cancelled alert reclaimed")
	}
	d = get()
	appendEvent(d)
	save(d)
	now = now.Add(24 * time.Hour)
	if !s.deliverAlert(ctx) {
		t.Fatal("did not expire old delivery")
	}
	pending(0)
	if get().Version != d.Version || len(get().Audit) != len(d.Audit) {
		t.Fatal("delivery changed review state")
	}
	statuses, err := db.AlertStatuses(ctx, s.Workspace)
	if err != nil || statuses["ops"].LastFailure != "expired" {
		t.Fatal(statuses, err)
	}
	_, raw, err := db.Load(ctx, s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private-token", "private-query", "private-url"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("stored receiver secrets")
		}
	}
}

func TestAlertRetry(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	result := integrations.Delivery{Retry: true}
	for i, delay := range []int64{30, 120, 600} {
		if wait := retryAt(result, i, now) - now.Unix(); wait < delay || wait > delay+delay/5 {
			t.Fatal(wait)
		}
	}
	if retryAt(result, 3, now) != 0 || retryAt(integrations.Delivery{Failure: "credentials"}, 0, now) != 0 {
		t.Fatal("retried terminal failure")
	}
	for _, header := range []string{"900", now.Add(15 * time.Minute).Format(http.TimeFormat)} {
		result.RetryAfter = header
		if retryAt(result, 0, now) != now.Unix()+900 {
			t.Fatal(header)
		}
	}
}
