package control

import (
	"bytes"
	"cmc/internal/deployment"
	"cmc/internal/storage"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"time"
)

type Stage struct {
	Devices   []string `json:"devices"`
	Automatic bool     `json:"automatic"`
	Window    int      `json:"windowSeconds"`
	Minimum   int      `json:"minSuccess"`
	Maximum   int      `json:"maxFailure"`
	Rollback  int      `json:"rollbackAt,omitempty"`
}
type Plan struct {
	Stages   []Stage `json:"stages"`
	Recovery string  `json:"recovery,omitempty"`
}
type Progress struct {
	Plan
	Index   int       `json:"index"`
	Started time.Time `json:"started"`
	Status  string    `json:"status"`
}
type Device struct {
	Revoked  bool      `json:"revoked"`
	ID       string    `json:"id"`
	Target   string    `json:"target"`
	Assigned string    `json:"assigned"`
	Observed string    `json:"observed"`
	Status   string    `json:"status"`
	At       time.Time `json:"at"`
}

func (d *Document) revision(id string) *Revision {
	for i := range d.History {
		if d.History[i].ID == id {
			return &d.History[i]
		}
	}
	return nil
}
func (d *Document) plan(r Revision) (Plan, error) {
	var plan Plan
	if len(r.Rollout) == 0 {
		return plan, nil
	}
	bad := errors.New("invalid rollout, check stages, device IDs, thresholds and recovery")
	dec := json.NewDecoder(bytes.NewReader(r.Rollout))
	dec.DisallowUnknownFields()
	if dec.Decode(&plan) != nil || len(plan.Stages) == 0 {
		return plan, bad
	}
	if plan.Recovery != "" {
		prev := d.revision(plan.Recovery)
		if prev == nil || prev.Target != r.Target {
			return plan, bad
		}
	}
	used := map[string]bool{}
	for _, st := range plan.Stages {
		if len(st.Devices) == 0 || st.Window < 1 || st.Window > 604800 || st.Minimum < 1 || st.Minimum > 100 || st.Maximum < 0 || st.Maximum > 100 || st.Rollback < 0 || st.Rollback > 100 || st.Rollback > 0 && plan.Recovery == "" {
			return plan, bad
		}
		for _, id := range st.Devices {
			dev := d.Fleet[id]
			if used[id] || dev == nil || dev.Revoked || dev.Target != r.Target {
				return plan, bad
			}
			used[id] = true
		}
	}
	return plan, nil
}
func (r Revision) files() map[string][]byte {
	files := map[string][]byte{"managed-settings.json": []byte(r.Rendered)}
	for name, data := range r.Assets {
		files[name] = []byte(data)
	}
	return files
}
func hashes(files map[string][]byte) map[string]string {
	out := map[string]string{}
	for name, data := range files {
		h := sha256.Sum256(data)
		out[name] = hex.EncodeToString(h[:])
	}
	return out
}
func (s *Server) sign(d *Document, r Revision) error {
	if len(s.SigningKey) != ed25519.PrivateKeySize {
		return errors.New("missing key")
	}
	m := deployment.Manifest{Workspace: d.Workspace, Target: r.Target, Sequence: r.Sequence, ID: r.ID, Files: r.files()}
	pkg, e := deployment.Sign(m, s.SigningKey)
	if e != nil {
		return e
	}
	if d.Packages == nil {
		d.Packages = map[string][]byte{}
	}
	d.Packages[r.ID] = pkg
	return nil
}
func (s *Server) prepare(d *Document, r Revision) error {
	plan, e := d.plan(r)
	if e != nil {
		return e
	}
	if len(plan.Stages) > 0 || s.SigningKey != nil {
		if e = s.sign(d, r); e != nil {
			return e
		}
	}
	if len(plan.Stages) == 0 {
		return nil
	}
	d.Progress = &Progress{Plan: plan, Index: -1}
	d.advance(r.ID, time.Now())
	return nil
}
func (d *Document) advance(id string, now time.Time) {
	p := d.Progress
	if p.Index+1 == len(p.Stages) {
		p.Status = "complete"
		d.Record("system", "completed", id)
		return
	}
	p.Index++
	p.Started = now
	p.Status = "observing"
	for _, name := range p.Stages[p.Index].Devices {
		dev := d.Fleet[name]
		dev.Assigned = id
		dev.Status = "unknown"
	}
	d.Record("system", "stage assigned", id)
}
func (s *Server) recoverRelease(d *Document) bool {
	p := d.Progress
	prev := d.revision(p.Recovery)
	if prev == nil {
		return false
	}
	r := *prev
	r.Rollout = nil
	r.PR = 0
	r.Mode = d.Active.Mode
	r.Status = "recovery"
	r.Base = d.Version
	r.Sequence = d.Active.Sequence + 1
	sum := sha256.Sum256([]byte("recovery:" + d.Active.ID + ":" + prev.ID))
	r.ID = hex.EncodeToString(sum[:])
	if s.sign(d, r) != nil {
		return false
	}
	for _, dev := range d.Fleet {
		if dev.Assigned == d.Active.ID {
			dev.Assigned = r.ID
			dev.Status = "unknown"
		}
	}
	d.Active = &r
	d.History = append(d.History, r)
	d.Candidate = nil
	p.Status = "rolled back"
	d.Record("system", "automatic recovery", r.ID)
	return true
}
func (s *Server) evaluate(d *Document, now time.Time, manual bool) bool {
	p := d.Progress
	if p == nil || p.Status == "complete" || p.Status == "rolled back" {
		return false
	}
	st := p.Stages[p.Index]
	ok, bad := 0, 0
	for _, id := range st.Devices {
		dev := d.Fleet[id]
		if dev.Revoked || dev.Observed != d.Active.ID || dev.At.Before(p.Started) || now.Sub(dev.At) > 15*time.Minute {
			continue
		}
		switch dev.Status {
		case "verified":
			ok++
		case "failed", "restore_failed", "drift":
			bad++
		}
	}
	n := len(st.Devices)
	if st.Rollback > 0 && bad*100 >= st.Rollback*n && s.recoverRelease(d) {
		return true
	}
	status := "observing"
	switch {
	case bad*100 > st.Maximum*n || (st.Rollback > 0 && bad*100 >= st.Rollback*n):
		status = "paused"
	case now.Before(p.Started.Add(time.Duration(st.Window) * time.Second)):
		return false
	case ok*100 < st.Minimum*n:
		status = "paused"
	case manual || st.Automatic && p.Status == "observing":
		d.advance(d.Active.ID, now)
		return true
	default:
		status = "awaiting approval"
	}
	if status == p.Status {
		return false
	}
	p.Status = status
	d.Record("system", status, d.Active.ID)
	return true
}

// RunRollouts evaluates elapsed windows without requiring another device report.
func (s *Server) RunRollouts(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			d, e := s.Load(ctx)
			if e == nil && s.evaluate(d, now, false) {
				_ = s.Save(ctx, d)
			}
		}
	}
}

var deviceName = regexp.MustCompile("^[a-zA-Z0-9._-]{1,80}$")

func (d *Document) revokeDevice(id string) bool {
	for hash, name := range d.DeviceTokens {
		if id == name {
			delete(d.DeviceTokens, hash)
			d.Fleet[id].Revoked = true
			d.Fleet[id].Status = "unknown"
			return true
		}
	}
	return false
}
func (d *Document) enroll(id, target string) (string, bool) {
	if !deviceName.MatchString(id) || !slices.Contains([]string{"linux", "macos", "windows"}, target) || d.Fleet[id] != nil {
		return "", false
	}
	if d.Fleet == nil {
		d.Fleet = map[string]*Device{}
		d.DeviceTokens = map[string]string{}
	}
	secret := rand.Text()
	hash := sha256.Sum256([]byte(secret))
	d.DeviceTokens[hex.EncodeToString(hash[:])] = id
	d.Fleet[id] = &Device{ID: id, Target: target, Status: "unknown"}
	return secret, true
}
func (s *Server) device(w http.ResponseWriter, r *http.Request, d *Document, token string) {
	h := sha256.Sum256([]byte(token))
	dev := d.Fleet[d.DeviceTokens[hex.EncodeToString(h[:])]]
	if dev == nil {
		reject(w, 401, "unknown device")
		return
	}
	if r.Method == "GET" && r.URL.Path == "/api/assignment" {
		if dev.Assigned == "" {
			w.WriteHeader(204)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(d.Packages[dev.Assigned])
		return
	}
	if r.Method != "POST" || r.URL.Path != "/api/report" {
		reject(w, 405, "wrong method")
		return
	}
	var report deviceReport
	if !decode(w, r, &report) {
		return
	}
	code, message := s.recordReport(r.Context(), hex.EncodeToString(h[:]), report)
	if code != 200 {
		reject(w, code, message)
		return
	}
	respond(w, 200, map[string]bool{"ok": true})
}

type deviceReport struct {
	ID, Status, Observed string
	Hashes               map[string]string
	Sequence             int64
}

func (s *Server) recordReport(ctx context.Context, credential string, report deviceReport) (int, string) {
	// Only serialize the read-modify-write section. Do not hold the lock
	// while receiving the request body or writing the HTTP response.
	s.reports.Lock()
	defer s.reports.Unlock()
	d, err := s.Load(ctx)
	if err != nil {
		return 500, "cannot load workspace"
	}
	dev := d.Fleet[d.DeviceTokens[credential]]
	if dev == nil || dev.Revoked {
		return 401, "unknown device"
	}
	rev := d.revision(dev.Assigned)
	if rev == nil || report.ID != rev.ID || report.Sequence != rev.Sequence || !slices.Contains([]string{"verified", "failed", "drift", "restore_failed"}, report.Status) {
		return 409, "invalid report"
	}
	if report.Status == "verified" && !maps.Equal(report.Hashes, hashes(rev.files())) {
		return 409, "unexpected observed hashes"
	}
	observed := report.ID
	if report.Status == "drift" && report.Observed != "" {
		if len(report.Observed) != 64 {
			return 409, "invalid drift revision"
		}
		prev := d.revision(report.Observed)
		if prev == nil || prev.Target != dev.Target || prev.Sequence > rev.Sequence {
			return 409, "invalid drift revision"
		}
		observed = report.Observed
	}
	now := time.Now()
	if dev.Status != report.Status || dev.Observed != observed {
		d.Record("device/"+dev.ID, report.Status, observed)
	}
	dev.At = now
	dev.Status = report.Status
	dev.Observed = observed
	rolloutChanged := s.evaluate(d, now, false)
	err = s.save(ctx, d, rolloutChanged)
	if errors.Is(err, storage.ErrConflict) {
		return 409, "workspace changed"
	}
	if err != nil {
		return 500, "cannot save report"
	}
	if report.Status == "drift" && dev.Assigned != report.ID {
		return 409, "assignment superseded"
	}
	return 200, ""
}
