package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"maps"
	"slices"
)

const alertMigration = `
CREATE TABLE cmc_alerts (
 workspace TEXT NOT NULL, seq BIGINT NOT NULL, profile TEXT NOT NULL,
 action TEXT NOT NULL, occurred BIGINT NOT NULL, status TEXT NOT NULL,
 attempts INTEGER NOT NULL DEFAULT 0, due BIGINT NOT NULL,
 lease_until BIGINT NOT NULL DEFAULT 0, lease_id TEXT NOT NULL DEFAULT '',
 result TEXT NOT NULL DEFAULT '', failed_at BIGINT NOT NULL DEFAULT 0,
 PRIMARY KEY (workspace, seq, profile)
);
CREATE INDEX cmc_alerts_due ON cmc_alerts(workspace,status,due);
CREATE TABLE cmc_destinations (
 workspace TEXT NOT NULL, profile TEXT NOT NULL, binding TEXT NOT NULL UNIQUE,
 PRIMARY KEY (workspace,profile)
);`

// Never repurpose a name, even after all its deliveries have been pruned.
func (s *Store) BindDestinations(ctx context.Context, workspace string, bindings map[string]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, name := range slices.Sorted(maps.Keys(bindings)) {
		binding := bindings[name]
		if _, err = tx.ExecContext(ctx, `INSERT INTO cmc_destinations(workspace,profile,binding) VALUES($1,$2,$3) ON CONFLICT(workspace,profile) DO NOTHING`, workspace, name, binding); err != nil {
			return err
		}
		var existing string
		if err = tx.QueryRowContext(ctx, `SELECT binding FROM cmc_destinations WHERE workspace=$1 AND profile=$2`, workspace, name).Scan(&existing); err != nil {
			return err
		}
		if existing != binding {
			return errors.New("changed notification destination requires a new profile name")
		}
	}
	return tx.Commit()
}

type Alert struct {
	Seq, Occurred          int64
	Profile, Action, Lease string
	Attempts               int
}
type RemovedRoute struct {
	Profile, Action string
	At              int64
}

func saveAlerts(ctx context.Context, tx *sql.Tx, workspace string, alerts []Alert, removed []RemovedRoute) error {
	for _, r := range removed {
		if _, err := tx.ExecContext(ctx, `UPDATE cmc_alerts SET status='cancelled',due=$1,lease_id='',lease_until=0
 WHERE workspace=$2 AND profile=$3 AND action=$4 AND status='pending'`, r.At, workspace, r.Profile, r.Action); err != nil {
			return err
		}
	}
	for _, a := range alerts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO cmc_alerts(workspace,seq,profile,action,occurred,status,due)
 VALUES($1,$2,$3,$4,$5,'pending',$5)`, workspace, a.Seq, a.Profile, a.Action, a.Occurred); err != nil {
			return err
		}
	}
	return nil
}

const AlertLifetime = 24 * 60 * 60

func (s *Store) ClaimAlert(ctx context.Context, workspace string, now int64) (*Alert, error) {
	var a Alert
	err := s.db.QueryRowContext(ctx, `SELECT seq,profile,action,occurred FROM cmc_alerts
 WHERE workspace=$1 AND status='pending' AND due<=$2 AND lease_until<=$2
 ORDER BY due,seq,profile LIMIT 1`, workspace, now).Scan(&a.Seq, &a.Profile, &a.Action, &a.Occurred)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.Lease = rand.Text()
	result, err := s.db.ExecContext(ctx, `UPDATE cmc_alerts SET lease_id=$1,lease_until=$2
 WHERE workspace=$3 AND seq=$4 AND profile=$5 AND status='pending' AND due<=$6 AND lease_until<=$6`, a.Lease, now+30, workspace, a.Seq, a.Profile, now)
	if err != nil {
		return nil, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return nil, err
	}
	// A different worker may have failed a previous attempt between SELECT and UPDATE.
	err = s.db.QueryRowContext(ctx, `SELECT attempts FROM cmc_alerts WHERE workspace=$1 AND seq=$2 AND profile=$3 AND lease_id=$4`, workspace, a.Seq, a.Profile, a.Lease).Scan(&a.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// Verify the lease after reading current routing. Removing and immediately
// recreating a route must not revive a previously cancelled job.
func (s *Store) OwnsAlert(ctx context.Context, workspace string, a *Alert, now int64) bool {
	var one int
	return s.db.QueryRowContext(ctx, `SELECT 1 FROM cmc_alerts WHERE workspace=$1 AND seq=$2 AND profile=$3 AND lease_id=$4 AND status='pending' AND lease_until>$5`, workspace, a.Seq, a.Profile, a.Lease, now).Scan(&one) == nil
}

// due holds the completion time for terminal rows. Preserve any earlier failure
// category on a successful retry so owners can see both outcomes.
func (s *Store) FinishAlert(ctx context.Context, workspace string, a *Alert, now int64, failure string, retryAt int64) error {
	status, due := "accepted", now
	switch {
	case failure == "cancelled":
		status = "cancelled"
		failure = ""
	case retryAt > now:
		status = "pending"
		due = min(retryAt, a.Occurred+AlertLifetime)
	case failure != "":
		status = "failed"
	}
	_, err := s.db.ExecContext(ctx, `UPDATE cmc_alerts SET status=$1,due=$2,
 result=CASE WHEN $3='' THEN result ELSE $3 END,
 failed_at=CASE WHEN $3='' THEN failed_at ELSE $4 END,
 lease_id='',lease_until=0,attempts=attempts+1
 WHERE workspace=$5 AND seq=$6 AND profile=$7 AND lease_id=$8 AND status='pending' AND lease_until>$4`, status, due, failure, now, workspace, a.Seq, a.Profile, a.Lease)
	return err
}

func (s *Store) PruneAlerts(ctx context.Context, workspace string, now int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM cmc_alerts WHERE workspace=$1 AND (seq,profile) IN (
 SELECT seq,profile FROM cmc_alerts WHERE workspace=$1 AND status!='pending' AND due<=$2 LIMIT 100)`, workspace, now-7*AlertLifetime)
	return err
}

type AlertStatus struct {
	Pending     int
	LastSuccess int64
	LastFailure string
}

func (s *Store) AlertStatuses(ctx context.Context, workspace string) (map[string]AlertStatus, error) {
	rows, err := s.db.QueryContext(ctx, `WITH history AS (
 SELECT profile,status,due,result,ROW_NUMBER() OVER(PARTITION BY profile ORDER BY failed_at DESC,seq DESC) AS rn
 FROM cmc_alerts WHERE workspace=$1)
 SELECT profile,SUM(CASE WHEN status='pending' THEN 1 ELSE 0 END),
 MAX(CASE WHEN status='accepted' THEN due ELSE 0 END),
 MAX(CASE WHEN rn=1 THEN result ELSE '' END)
 FROM history GROUP BY profile`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]AlertStatus{}
	for rows.Next() {
		var name string
		var v AlertStatus
		if err = rows.Scan(&name, &v.Pending, &v.LastSuccess, &v.LastFailure); err != nil {
			return nil, err
		}
		out[name] = v
	}
	return out, rows.Err()
}
