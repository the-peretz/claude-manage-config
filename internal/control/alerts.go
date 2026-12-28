package control

import (
	"context"
	"errors"
	"maps"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"cmc/internal/integrations"
	"cmc/internal/storage"
)

type notificationRoute struct {
	Profile string   `json:"profile"`
	Actions []string `json:"actions"`
}

type profileStatus struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Pending     int    `json:"pending"`
	LastSuccess string `json:"lastSuccess,omitempty"`
	LastFailure string `json:"lastFailure,omitempty"`
}

func routed(routes []notificationRoute, profile, action string) bool {
	for _, r := range routes {
		if r.Profile == profile && slices.Contains(r.Actions, action) {
			return true
		}
	}
	return false
}

func (s *Server) notificationRoutes(w http.ResponseWriter, r *http.Request, d *Document, actor string, view func()) {
	switch r.Method {
	case http.MethodGet:
		statuses, err := s.Store.AlertStatuses(r.Context(), s.Workspace)
		if err != nil {
			reject(w, 500, "cannot read notification status")
			return
		}
		profiles := []profileStatus{}
		for _, name := range slices.Sorted(maps.Keys(s.Destinations)) {
			st := statuses[name]
			p := profileStatus{Name: name, Type: s.Destinations[name].Type(), Pending: st.Pending, LastFailure: st.LastFailure}
			if st.LastSuccess != 0 {
				p.LastSuccess = time.Unix(st.LastSuccess, 0).UTC().Format(time.RFC3339)
			}
			profiles = append(profiles, p)
		}
		respond(w, 200, struct {
			Version  int64               `json:"version"`
			Label    string              `json:"label"`
			Profiles []profileStatus     `json:"profiles"`
			Actions  []string            `json:"actions"`
			Routes   []notificationRoute `json:"routes"`
		}{d.Version, s.NotificationLabel, profiles, deploymentActions, append([]notificationRoute{}, d.Routes...)})
	case http.MethodPost:
		var in struct {
			Version int64
			Routes  []notificationRoute
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Version != d.Version {
			reject(w, 409, "workspace changed, reload before submitting")
			return
		}
		if in.Routes == nil {
			reject(w, 400, "provide notification routes")
			return
		}
		names := map[string]bool{}
		for _, route := range in.Routes {
			if names[route.Profile] || s.Destinations[route.Profile] == nil || len(route.Actions) == 0 {
				reject(w, 400, "select provisioned profiles and actions")
				return
			}
			names[route.Profile] = true
			for i, action := range route.Actions {
				if !slices.Contains(deploymentActions, action) || slices.Contains(route.Actions[:i], action) {
					reject(w, 400, "select unique deployment actions")
					return
				}
			}
		}
		for _, route := range d.Routes {
			for _, action := range route.Actions {
				if !routed(in.Routes, route.Profile, action) {
					d.removed = append(d.removed, storage.RemovedRoute{Profile: route.Profile, Action: action, At: s.now().Unix()})
				}
			}
		}
		d.Routes = in.Routes
		d.Record(actor, "notification routes", strings.Join(slices.Sorted(maps.Keys(names)), ","))
		if s.commit(w, r, d) {
			view()
		}
	default:
		reject(w, 405, "method not allowed")
	}
}

func (s *Server) newAlerts(d *Document) []storage.Alert {
	var alerts []storage.Alert
	if len(d.Routes) == 0 {
		return nil
	}
	for i, event := range d.Audit[d.sent:] {
		if !slices.Contains(deploymentActions, event.Action) {
			continue
		}
		for _, route := range d.Routes {
			if s.Destinations[route.Profile] != nil && slices.Contains(route.Actions, event.Action) {
				alerts = append(alerts, storage.Alert{Seq: int64(d.sent + i + 1), Occurred: event.At.Unix(), Profile: route.Profile, Action: event.Action})
			}
		}
	}
	return alerts
}

func retryAt(result integrations.Delivery, attempt int, now time.Time) int64 {
	delays := [...]int64{30, 120, 600}
	if !result.Retry || attempt >= len(delays) {
		return 0
	}
	delay := delays[attempt]
	due := now.Unix() + delay + rand.Int64N(delay/5+1)
	if seconds, err := strconv.ParseUint(result.RetryAfter, 10, 64); err == nil || errors.Is(err, strconv.ErrRange) {
		due = max(due, now.Unix()+int64(min(seconds, uint64(storage.AlertLifetime))))
	} else if date, err := http.ParseTime(result.RetryAfter); err == nil {
		due = max(due, date.Unix())
	}
	return due
}

func (s *Server) deliverAlert(ctx context.Context) bool {
	now := s.now().Unix()
	job, err := s.Store.ClaimAlert(ctx, s.Workspace, now)
	if err != nil || job == nil {
		return false
	}
	finish := func(failure string, retry int64) bool {
		return s.Store.FinishAlert(ctx, s.Workspace, job, s.now().Unix(), failure, retry) == nil
	}
	deadline := job.Occurred + storage.AlertLifetime
	if now >= deadline {
		return finish("expired", 0)
	}
	d, err := s.Load(ctx)
	if err != nil {
		return false
	}
	target := s.Destinations[job.Profile]
	if target == nil || !slices.Contains(deploymentActions, job.Action) || !routed(d.Routes, job.Profile, job.Action) {
		return finish("cancelled", 0)
	}
	if !s.Store.OwnsAlert(ctx, s.Workspace, job, s.now().Unix()) {
		return false
	}
	remaining := time.Unix(deadline, 0).Sub(s.now())
	if remaining <= 0 {
		return finish("expired", 0)
	}
	send, cancel := context.WithTimeout(ctx, remaining)
	defer cancel()
	result := target.Send(send, job.Action, job.Seq, job.Occurred)
	if ctx.Err() != nil {
		return false
	}
	return finish(result.Failure, retryAt(result, job.Attempts, s.now()))
}

// RunAlerts claims at most one job at a time and backs off on idle or SQL errors.
func (s *Server) RunAlerts(ctx context.Context) {
	prune := time.NewTicker(time.Minute)
	defer prune.Stop()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-prune.C:
			_ = s.Store.PruneAlerts(ctx, s.Workspace, s.now().Unix())
		case <-timer.C:
			if s.deliverAlert(ctx) {
				timer.Reset(0)
			} else {
				timer.Reset(2 * time.Second)
			}
		}
	}
}
