package control

import (
	"cmc/internal/deployment"
	"cmc/internal/storage"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"time"
)

type Stage struct {
	Selector  *Selector `json:"selector,omitempty"`
	Devices   []string  `json:"devices"`
	Automatic bool      `json:"automatic"`
	Window    int       `json:"windowSeconds"`
	Minimum   int       `json:"minSuccess"`
	Maximum   int       `json:"maxFailure"`
	Rollback  int       `json:"rollbackAt,omitempty"`
}
type Plan struct {
	Stages   []Stage `json:"stages"`
	Recovery string  `json:"recovery,omitempty"`
}
type Progress struct {
	BlockedDevice string `json:"blockedDevice,omitempty"`
	Plan
	Index   int       `json:"index"`
	Started time.Time `json:"started"`
	Status  string    `json:"status"`
}
type Device struct {
	Department string    `json:"department,omitempty"`
	Groups     []string  `json:"groups,omitempty"`
	Revoked    bool      `json:"revoked"`
	ID         string    `json:"id"`
	Target     string    `json:"target"`
	Assigned   string    `json:"assigned"`
	Observed   string    `json:"observed"`
	Status     string    `json:"status"`
	At         time.Time `json:"at"`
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
	if len(r.Rollout) == 0 {
		return Plan{}, nil
	}
	plan, err := decodePlan(r.Rollout)
	if err != nil {
		return plan, err
	}
	return plan, d.validatePlan(r.Target, plan)
}

func (d *Document) ineligible(target string, ids []string) string {
	for _, id := range ids {
		dev := d.Fleet[id]
		if dev == nil || dev.Revoked || dev.Target != target {
			return id
		}
	}
	return ""
}

func (d *Document) validatePlan(target string, plan Plan) error {
	if plan.Recovery != "" {
		prev := d.revision(plan.Recovery)
		if prev == nil || prev.Target != target {
			return errors.New("choose a recovery revision for this platform")
		}
	}
	used := map[string]int{}
	for i, st := range plan.Stages {
		if st.Selector != nil && !st.Selector.valid() {
			return fmt.Errorf("stage %d has an invalid selector", i+1)
		}
		if len(st.Devices) == 0 {
			return fmt.Errorf("stage %d requires at least one device", i+1)
		}
		if st.Window < 1 || st.Window > 604800 || st.Minimum < 1 || st.Minimum > 100 || st.Maximum < 0 || st.Maximum > 100 || st.Rollback < 0 || st.Rollback > 100 || st.Rollback > 0 && plan.Recovery == "" {
			return fmt.Errorf("stage %d has invalid window, thresholds or recovery", i+1)
		}
		for _, id := range st.Devices {
			if !deviceName.MatchString(id) {
				return fmt.Errorf("stage %d has invalid device ID %q", i+1, id)
			}
			if prior := used[id]; prior != 0 {
				return fmt.Errorf("stage %d repeats device %q from stage %d", i+1, id, prior)
			}
			used[id] = i + 1
		}
		if id := d.ineligible(target, st.Devices); id != "" {
			return fmt.Errorf("stage %d device %q is missing, revoked or on another platform", i+1, id)
		}
	}
	return nil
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
	d.advance(&r, time.Now())
	return nil
}
func (d *Document) advance(r *Revision, now time.Time) {
	id := r.ID
	p := d.Progress
	if p.Index+1 == len(p.Stages) {
		p.Status = "complete"
		d.Record("system", "completed", id)
		return
	}
	if p.BlockedDevice != "" {
		return
	}
	if bad := d.ineligible(r.Target, p.Stages[p.Index+1].Devices); bad != "" {
		p.Status = "paused"
		p.BlockedDevice = bad
		d.Record("system", "paused", id)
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
	if p == nil || p.Index < 0 || p.Status == "complete" || p.Status == "rolled back" {
		return false
	}
	st := p.Stages[p.Index]
	ok, bad := 0, 0
	for _, id := range st.Devices {
		dev := d.Fleet[id]
		if dev == nil || dev.Target != d.Active.Target || dev.Revoked || dev.Observed != d.Active.ID || dev.At.Before(p.Started) || now.Sub(dev.At) > 15*time.Minute {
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
	// Keep monitoring the last assigned stage for recovery while expansion is blocked.
	if p.BlockedDevice != "" {
		return false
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
		d.advance(d.Active, now)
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
		case <-ticker.C:
			d, e := s.Load(ctx)
			if e == nil && s.evaluate(d, time.Now(), false) {
				// A conflicting write is retried from a fresh snapshot on the next tick.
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
