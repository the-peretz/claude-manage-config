package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAlertLease(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { alertLease(t, filepath.Join(t.TempDir(), "alerts.db")) })
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("CMC_TEST_POSTGRES")
		if dsn == "" {
			t.Skip("set CMC_TEST_POSTGRES for disposable database")
		}
		alertLease(t, dsn)
	})
}

func alertLease(t *testing.T, dsn string) {
	ctx := context.Background()
	key := fmt.Sprint(time.Now().UnixNano())
	open := func() *Store {
		s, err := Open(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	a, b := open(), open()
	if err := a.BindDestinations(ctx, key, map[string]string{"ops": key + "one"}); err != nil {
		t.Fatal(err)
	}
	if b.BindDestinations(ctx, key, map[string]string{"ops": key + "two"}) == nil {
		t.Fatal("reused profile name")
	}
	if b.BindDestinations(ctx, key+"other", map[string]string{"events": key + "one"}) == nil {
		t.Fatal("duplicate label and destination across workspaces")
	}
	if b.BindDestinations(ctx, key, map[string]string{"events": key + "one"}) == nil {
		t.Fatal("duplicate destination alias")
	}
	now := int64(1000)
	job := Alert{Seq: 42, Profile: "ops", Action: "paused", Occurred: now}
	if err := a.SaveWithAlerts(ctx, key, 0, []byte("bad"), []Alert{job, job}, nil); err == nil {
		t.Fatal("duplicate key committed")
	}
	if v, _, err := b.Load(ctx, key); err != nil || v != 0 {
		t.Fatal("failed to roll back", err)
	}
	if err := a.SaveWithAlerts(ctx, key, 0, []byte("ok"), []Alert{job}, nil); err != nil {
		t.Fatal(err)
	}
	if err := b.SaveWithAlerts(ctx, key, 0, []byte("bad"), []Alert{{Seq: 43, Profile: "ops", Occurred: now}}, nil); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	claim := func(s *Store, at int64, want bool) *Alert {
		t.Helper()
		x, err := s.ClaimAlert(ctx, key, at)
		if err != nil || (x != nil) != want {
			t.Fatal(x, err)
		}
		return x
	}
	first := claim(a, now, true)
	claim(b, now+29, false)
	next := claim(b, now+30, true)
	if first.Lease == next.Lease {
		t.Fatal("reused lease")
	}
	if err := a.FinishAlert(ctx, key, first, now+31, "", 0); err != nil || !b.OwnsAlert(ctx, key, next, now+31) {
		t.Fatal("stale lease", err)
	}
	if err := b.FinishAlert(ctx, key, next, now+31, "throttled", now+75); err != nil {
		t.Fatal(err)
	}
	restarted := open()
	claim(restarted, now+74, false)
	retry := claim(restarted, now+75, true)
	if retry.Attempts != 1 || retry.Seq != 42 {
		t.Fatal(retry)
	}
	if err := restarted.FinishAlert(ctx, key, retry, now+76, "", 0); err != nil {
		t.Fatal(err)
	}
	stats, err := a.AlertStatuses(ctx, key)
	if err != nil || stats["ops"] != (AlertStatus{LastSuccess: now + 76, LastFailure: "throttled"}) {
		t.Fatal(stats, err)
	}
	if v, _, err := b.Load(ctx, key); err != nil || v != 1 {
		t.Fatal(v, err)
	}
	if err = a.PruneAlerts(ctx, key, now+76+7*AlertLifetime); err != nil {
		t.Fatal(err)
	}
	if stats, err = a.AlertStatuses(ctx, key); err != nil || len(stats) != 0 {
		t.Fatal(stats, err)
	}
}
