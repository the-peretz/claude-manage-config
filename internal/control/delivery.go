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
	Schedule *Schedule `json:"schedule,omitempty"`
	Stages   []Stage   `json:"stages"`
	Recovery string    `json:"recovery,omitempty"`
}
type Progress struct {
	LastEvaluatedAt time.Time `json:"lastEvaluatedAt,omitzero"`
	PendingIndex    *int      `json:"pendingIndex,omitempty"`
	BlockedDevice   string    `json:"blockedDevice,omitempty"`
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

var errExpired = errors.New("schedule expired, submit a new draft")

func (s *Server) prepare(d *Document, r Revision, plan Plan) error {
	if gate(plan.Schedule, s.now()) == "expired" {
		return errExpired
	}
	if len(plan.Stages) > 0 || s.SigningKey != nil {
		if err := s.sign(d, r); err != nil {
			return err
		}
	}
	d.Progress = nil
	if len(plan.Stages) > 0 {
		d.Progress = &Progress{Plan: plan, Index: -1}
		s.evaluateRollout(d, &r, false)
		if d.Progress.Status == "expired" {
			return errExpired
		}
	}
	return nil
}

const evidenceFreshness = 15 * time.Minute

// A replica with a slower clock must not use evidence from its future.
func (dev *Device) freshAt(now time.Time) bool {
	return !dev.At.IsZero() && !dev.At.After(now) && now.Sub(dev.At) <= evidenceFreshness
}

func (dev *Device) assign(id string) {
	dev.Assigned = id
	dev.Status = "unknown"
	dev.Observed = ""
	dev.At = time.Time{}
}

func (d *Document) advance(r *Revision, now time.Time, blocked string) bool {
	p := d.Progress
	if !p.hasNext() {
		p.Status = "complete"
		d.Record("system", "completed", r.ID)
		return true
	}
	next := p.Index + 1
	stage := p.Stages[next]
	switch gate(p.Schedule, now) {
	case "expired":
		return d.expire(r.ID)
	case "scheduled":
		if p.Status == "scheduled" {
			return false
		}
		p.Status = "scheduled"
		p.PendingIndex = &next
		d.Record("system", "scheduled", r.ID)
		return true
	}
	p.PendingIndex = nil
	if blocked != "" {
		p.Status = "paused"
		p.BlockedDevice = blocked
		d.Record("system", "paused", r.ID)
		return true
	}
	p.Index = next
	p.Started = now
	p.Status = "observing"
	for _, name := range stage.Devices {
		d.Fleet[name].assign(r.ID)
	}
	d.Record("system", "stage assigned", r.ID)
	return true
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
			dev.assign(r.ID)
		}
	}
	d.Active = &r
	d.History = append(d.History, r)
	d.Candidate = nil
	p.Status = "rolled back"
	p.PendingIndex = nil
	d.Record("system", "automatic recovery", r.ID)
	return true
}
func (s *Server) evaluate(d *Document, manual bool) bool {
	return s.evaluateRollout(d, d.Active, manual)
}

// Approval evaluates the newly signed revision before it becomes Active.
func (s *Server) evaluateRollout(d *Document, r *Revision, manual bool) bool {
	p := d.Progress
	if p == nil || p.Status == "complete" || p.Status == "rolled back" {
		return false
	}
	var blocked string
	if !p.terminal() && p.BlockedDevice == "" && p.hasNext() {
		blocked = d.ineligible(r.Target, p.Stages[p.Index+1].Devices)
	}
	now := s.now()
	if manual && (p.terminal() || p.Index < 0 || p.hasNext() && gate(p.Schedule, now) != "open") {
		return false
	}
	var ok, bad int
	if p.Index >= 0 {
		var validThrough time.Time
		ok, bad, validThrough = d.stageReports(now)
		// A large report scan can span an assignment boundary. Recheck the
		// clock after both scans and defer if the counts could have changed.
		decision := s.now()
		if decision.Before(now) || (!validThrough.IsZero() && decision.After(validThrough)) {
			return false
		}
		if manual && p.hasNext() && gate(p.Schedule, decision) != "open" {
			return false
		}
		now = decision
	}
	if !s.evaluateStage(d, r, now, blocked, manual, ok, bad) {
		return false
	}
	p.LastEvaluatedAt = now
	return true
}

func (d *Document) stageReports(now time.Time) (ok, bad int, validThrough time.Time) {
	p := d.Progress
	st := p.Stages[p.Index]

	for _, id := range st.Devices {
		dev := d.Fleet[id]
		if dev == nil || dev.Target != d.Active.Target || dev.Revoked || dev.Assigned != d.Active.ID || (dev.Status != "drift" && dev.Observed != d.Active.ID) || dev.At.Before(p.Started) || !dev.freshAt(now) {
			continue
		}
		switch dev.Status {
		case "verified":
			ok++
		case "failed", "restore_failed", "drift":
			bad++
		default:
			continue
		}
		until := dev.At.Add(evidenceFreshness)
		if validThrough.IsZero() || until.Before(validThrough) {
			validThrough = until
		}
	}
	return ok, bad, validThrough
}

func (s *Server) evaluateStage(d *Document, r *Revision, now time.Time, blocked string, manual bool, ok, bad int) bool {
	p := d.Progress
	if p.Index < 0 {
		if p.terminal() {
			return false
		}
		if p.BlockedDevice != "" {
			if gate(p.Schedule, now) == "expired" {
				return d.expire(d.Active.ID)
			}
			return false
		}
		return d.advance(r, now, blocked)
	}
	st := p.Stages[p.Index]
	n := len(st.Devices)
	if st.Rollback > 0 && bad*100 >= st.Rollback*n && s.recoverRelease(d) {
		return true
	}
	// Even cancellation, expiry and revoked recipients leave assigned devices
	// exposed. Only stop expansion after checking for authorized recovery.
	if p.terminal() {
		return false
	}
	if p.hasNext() && gate(p.Schedule, now) == "expired" {
		return d.expire(d.Active.ID)
	}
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
	case manual || st.Automatic && (p.Status == "observing" || p.Status == "scheduled"):
		return d.advance(r, now, blocked)
	default:
		status = "awaiting approval"
	}
	if status == p.Status {
		return false
	}
	p.PendingIndex = nil
	p.Status = status
	d.Record("system", status, d.Active.ID)
	return true
}

func (s *Server) tick(ctx context.Context) {
	var check *schedulerCheck
	err := s.update(ctx, func(d *Document) {
		check = nil
		if d.Active == nil || d.Progress == nil {
			return
		}
		// A failed write is left for the next tick.
		if s.evaluate(d, false) && s.Save(ctx, d) != nil {
			return
		}
		check = &schedulerCheck{d.Active.ID, d.Version, s.now()}
	})
	if err == nil && check != nil {
		s.lastCheck.Store(check)
	}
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
			s.tick(ctx)
		}
	}
}

var deviceName = regexp.MustCompile("^[a-zA-Z0-9._-]{1,80}$")
var revisionID = regexp.MustCompile("^[0-9a-f]{64}$")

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
func (s *Server) device(w http.ResponseWriter, r *http.Request, token string) {
	h := sha256.Sum256([]byte(token))
	credential := hex.EncodeToString(h[:])
	// A report is checked on the document that it changes.
	if r.Method == "POST" && r.URL.Path == "/api/report" {
		var report deviceReport
		if !decode(w, r, &report) {
			return
		}
		code, message := s.recordReport(r.Context(), credential, report)
		if code != 200 {
			reject(w, code, message)
			return
		}
		respond(w, 200, map[string]bool{"ok": true})
		return
	}
	d, ok := s.read(w, r)
	if !ok {
		return
	}
	dev := d.Fleet[d.DeviceTokens[credential]]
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
	reject(w, 405, "wrong method")
}

type deviceReport struct {
	ID, Status, Observed string
	Hashes               map[string]string
	Sequence             int64
}

func (s *Server) recordReport(ctx context.Context, credential string, report deviceReport) (code int, message string) {
	err := s.update(ctx, func(d *Document) {
		code, message = s.applyReport(ctx, d, credential, report)
	})
	if err != nil {
		return 500, "cannot load workspace"
	}
	return code, message
}

func (s *Server) applyReport(ctx context.Context, d *Document, credential string, report deviceReport) (int, string) {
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
		if !revisionID.MatchString(report.Observed) {
			return 409, "invalid drift revision"
		}
		// A restored database does not hold releases approved after its backup.
		// Record the drift without one, so that the device can be repaired.
		switch prev := d.revision(report.Observed); {
		case prev == nil:
			observed = ""
		case prev.Target != dev.Target || prev.Sequence > rev.Sequence:
			return 409, "invalid drift revision"
		default:
			observed = report.Observed
		}
	}
	now := s.now()
	if dev.Status != report.Status || dev.Observed != observed {
		d.Record("device/"+dev.ID, report.Status, observed)
	}
	dev.At = now
	dev.Status = report.Status
	dev.Observed = observed
	rolloutChanged := s.evaluate(d, false)
	err := s.save(ctx, d, rolloutChanged)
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
