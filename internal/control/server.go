// Package control manages workspace drafts, approvals and identity.
package control

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"cmc/internal/auth"
	"cmc/internal/identity"
	"cmc/internal/integrations"
	"cmc/internal/policy"
	"cmc/internal/storage"
	"cmc/internal/telemetry"
)

// GitVerifier returns the revision ID verified in a reviewed, protected-branch merge.
type GitVerifier interface {
	Verify(ctx context.Context, workspace string, pr int, id string) (string, error)
}

type schedulerCheck struct {
	id      string
	version int64
	at      time.Time
}

type Server struct {
	NotificationLabel string
	Destinations      map[string]*integrations.Destination
	lastCheck         atomic.Pointer[schedulerCheck]
	clock             func() time.Time
	// writes serializes every load-modify-save of this instance.
	writes sync.Mutex
	// index answers requests that need no document; indexing shares its rebuild.
	index    atomic.Pointer[accessIndex]
	indexing sync.Mutex
	// Test seams: before the write lock is taken, and after the document that
	// is about to be changed has been loaded.
	beforeWrite, afterLoad func()
	GitProfiles            map[string]GitVerifier
	MetricProfiles         map[string]*telemetry.Exporter
	SSO                    *identity.Manager
	Metrics                *telemetry.Exporter
	SigningKey             ed25519.PrivateKey
	Store                  *storage.Store
	Workspace              string
	Git                    GitVerifier
	Web                    http.Handler
	// PrepareRelease may stage signed delivery data before the approval commits.
	// It must not publish anything before the workspace transaction succeeds.
	// It is called again for the same revision if that transaction loses against
	// another server instance and the approval is retried.
	PrepareRelease func(context.Context, *Document, Revision) error
}

type Revision struct {
	Assets   map[string]string `json:"assets,omitempty"`
	ID       string            `json:"id"`
	YAML     string            `json:"yaml"`
	Target   string            `json:"target"`
	Rendered string            `json:"rendered"`
	Status   string            `json:"status"`
	Mode     string            `json:"mode"`
	Renderer string            `json:"renderer"`
	Rollout  json.RawMessage   `json:"rollout,omitempty"`
	Base     int64             `json:"base"`
	Sequence int64             `json:"sequence"`
	PR       int               `json:"pr,omitempty"`
}

type Event struct {
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	ID     string    `json:"id,omitempty"`
}

type State struct {
	Progress  *Progress         `json:"progress,omitempty"`
	Workspace string            `json:"workspace"`
	Version   int64             `json:"version"`
	Mode      string            `json:"mode"`
	Candidate *Revision         `json:"candidate,omitempty"`
	Active    *Revision         `json:"active,omitempty"`
	History   []Revision        `json:"history"`
	Devices   []json.RawMessage `json:"devices"`
	Audit     []Event           `json:"audit"`
}

// Document is private. Serialize only State for human clients.
type Document struct {
	// Generation tracks every SQL write, including routine reports.
	Generation   int64 `json:"generation,omitempty"`
	sent         int
	conflicted   bool                // the last save lost against another writer
	Routes       []notificationRoute `json:"notificationRoutes,omitempty"`
	removed      []storage.RemovedRoute
	Selected     *Selection `json:"selected,omitempty"`
	Fleet        map[string]*Device
	DeviceTokens map[string]string
	Packages     map[string][]byte
	State
	Accounts map[string]auth.Account
	Tokens   auth.Tokens
}

func (d *Document) Record(actor, action, id string) {
	d.Audit = append(d.Audit, Event{time.Now().UTC(), actor, action, id})
}

func (s *Server) Bootstrap(ctx context.Context, username, password string) error {
	v, _, err := s.Store.Load(ctx, s.Workspace)
	if err != nil || v != 0 {
		return err
	}
	if strings.HasPrefix(username, "service/") || strings.TrimSpace(username) == "" || strings.TrimSpace(password) == "" || s.Workspace == "" {
		return errors.New("initial workspace requires a name, username and CMC_PASSWORD")
	}
	owner, err := auth.Local(password, auth.Roles)
	if err != nil {
		return err
	}
	d := &Document{State: State{Workspace: s.Workspace, Mode: "dashboard", Devices: []json.RawMessage{}, History: []Revision{}}, Accounts: map[string]auth.Account{username: owner}, Tokens: auth.Tokens{}}
	d.Record(username, "bootstrap", "")
	err = s.Save(ctx, d)
	if errors.Is(err, storage.ErrConflict) {
		return nil
	}
	return err
}

func (s *Server) Load(ctx context.Context) (*Document, error) {
	version, data, err := s.Store.Load(ctx, s.Workspace)
	if err != nil {
		return nil, err
	}
	var d Document
	if err = json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	if d.Generation == 0 {
		// Older snapshots used the review version as the SQL generation.
		d.Generation = d.Version
	}
	if d.Workspace != s.Workspace || d.Generation != version || d.Version < 1 || d.Version > version {
		return nil, errors.New("inconsistent workspace")
	}
	d.sent = len(d.Audit)
	return &d, nil
}

func (s *Server) Save(ctx context.Context, d *Document) error {
	return s.save(ctx, d, true)
}

func (s *Server) save(ctx context.Context, d *Document, reviewChanged bool) error {
	if d.Workspace != s.Workspace {
		return errors.New("workspace mismatch")
	}
	next := *d
	next.Generation++
	if reviewChanged {
		next.Version++
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err = s.Store.SaveWithAlerts(ctx, s.Workspace, d.Generation, data, s.newAlerts(d), d.removed); err == nil {
		d.removed = nil
		d.Generation = next.Generation
		d.Version = next.Version
		for _, event := range d.Audit[d.sent:] {
			s.exporter(s.selection(d).Metrics).Record(event.Action)
		}
		d.sent = len(d.Audit)
		s.publish(s.indexOf(d))
	}
	d.conflicted = errors.Is(err, storage.ErrConflict)
	return err
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
func reject(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeStrict(w, r, v)
}

func (s *Server) commit(w http.ResponseWriter, r *http.Request, d *Document) bool {
	return s.commitChange(w, r, d, true)
}

func (s *Server) commitChange(w http.ResponseWriter, r *http.Request, d *Document, reviewChanged bool) bool {
	err := s.save(r.Context(), d, reviewChanged)
	if errors.Is(err, storage.ErrConflict) {
		reject(w, 409, "workspace changed, reload before submitting")
	} else if err != nil {
		reject(w, 500, "cannot save workspace")
	}
	return err == nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		// Only the files under /assets/ are named after their content. The page
		// that names them must be fetched again after an upgrade.
		if !strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		if s.Web != nil {
			s.Web.ServeHTTP(w, r)
		} else {
			http.NotFound(w, r)
		}
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	sso := strings.HasPrefix(r.URL.Path, "/api/sso/")
	login := r.Method == "POST" && r.URL.Path == "/api/login"
	device := r.URL.Path == "/api/assignment" || r.URL.Path == "/api/report"
	token, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	// Refuse unknown credentials before receiving the body or reading the workspace.
	if !sso && !login {
		if !found {
			reject(w, 401, "invalid credentials")
			return
		}
		if !s.admit(w, r, token, device) {
			return
		}
	}
	// Receive the body first, so that a slow client never holds a loaded
	// document or the write lock.
	rewind := bufferBody(w, r)
	switch {
	case sso:
		s.sso(w, r)
		return
	case login:
		s.login(w, r, rewind)
		return
	case device:
		s.device(w, r, token)
		return
	}
	// A preview is a POST that changes nothing.
	if r.Method != "POST" || r.URL.Path == "/api/preview" {
		if d, ok := s.read(w, r); ok {
			s.member(w, r, d, token, "", nil)
		}
		return
	}
	var merged string
	if r.URL.Path == "/api/approve" {
		var ok bool
		if merged, ok = s.verifyMerge(w, r, token); !ok {
			return
		}
	}
	var hashed *newAccount
	if r.URL.Path == "/api/accounts" {
		var ok bool
		if hashed, ok = s.hashPassword(w, r, token); !ok {
			return
		}
	}
	s.apply(w, r, rewind, func(w http.ResponseWriter, d *Document) {
		s.member(w, r, d, token, merged, hashed)
	})
}

func (s *Server) read(w http.ResponseWriter, r *http.Request) (*Document, bool) {
	d, err := s.Load(r.Context())
	if err != nil {
		reject(w, 500, "cannot load workspace")
		return nil, false
	}
	return d, true
}

func (s *Server) login(w http.ResponseWriter, r *http.Request, rewind func()) {
	x, err := s.currentAccess(r.Context())
	if err != nil {
		reject(w, 500, "cannot load workspace")
		return
	}
	var in struct{ Username, Password string }
	if !decode(w, r, &in) {
		return
	}
	// The password check is slow by design, so it runs before the write lock.
	checked := x.accounts[in.Username]
	if !checked.Check(in.Password) {
		reject(w, 401, "invalid credentials")
		return
	}
	s.apply(w, r, rewind, func(w http.ResponseWriter, d *Document) {
		account := d.Accounts[in.Username]
		if len(account.Roles) == 0 || !bytes.Equal(account.Password, checked.Password) {
			reject(w, 401, "invalid credentials")
			return
		}
		s.session(w, r, d, in.Username, account.Roles)
	})
}

type changeRequest struct {
	Integrations                               *Selection
	Version                                    int64
	YAML, Target, ID, Mode, Username, Password string
	ReplaceActiveID                            string `json:"replaceActiveId"`
	PR                                         int
	Roles                                      []string
	Rollout                                    json.RawMessage
}

// verifyMerge asks the Git provider about a candidate before the write lock is
// taken. It returns the verified revision ID, or an empty string when there is
// nothing to verify. All other rejections are left to member, which repeats
// every check on the document that will be changed.
func (s *Server) verifyMerge(w http.ResponseWriter, r *http.Request, token string) (string, bool) {
	d, ok := s.read(w, r)
	if !ok {
		return "", false
	}
	c, ok := d.Tokens.Authenticate(token, time.Now())
	if !ok || !c.Has("approver") {
		return "", true
	}
	var in changeRequest
	if !decode(w, r, &in) {
		return "", false
	}
	rev := d.Candidate
	if in.Version != d.Version || d.Mode != "git" || rev == nil || rev.ID != in.ID || rev.Mode != d.Mode || in.PR < 1 {
		return "", true
	}
	verifier := s.verifier(s.selection(d).Git)
	if verifier == nil {
		return "", true
	}
	id, err := verifier.Verify(r.Context(), d.Workspace, in.PR, rev.ID)
	if err != nil || id != rev.ID {
		reject(w, 403, "cannot verify merge")
		return "", false
	}
	return id, true
}

type newAccount struct {
	account auth.Account
	err     error
}

var localAccount = auth.Local

// hashPassword does the slow part of creating an account before the write lock
// is taken, and only for an owner. It returns nil when there is nothing to hash.
// All rejections of the request are left to member, which makes every check on
// the document that will be changed.
func (s *Server) hashPassword(w http.ResponseWriter, r *http.Request, token string) (*newAccount, bool) {
	d, ok := s.read(w, r)
	if !ok {
		return nil, false
	}
	c, ok := d.Tokens.Authenticate(token, time.Now())
	if !ok || !c.Has("owner") {
		return nil, true
	}
	var in changeRequest
	discard := &response{header: http.Header{}}
	if !decode(discard, r, &in) || len(in.Roles) == 0 || !validRoles(in.Roles) || !validLogin(in.Username, in.Password) {
		return nil, true
	}
	account, err := localAccount(in.Password, in.Roles)
	return &newAccount{account, err}, true
}

func validLogin(username, password string) bool {
	return !strings.HasPrefix(username, "service/") && strings.TrimSpace(username) != "" && strings.TrimSpace(password) != ""
}

// member serves a request made with a session or service token.
func (s *Server) member(w http.ResponseWriter, r *http.Request, d *Document, token, merged string, hashed *newAccount) {
	ctx := r.Context()
	c, ok := d.Tokens.Authenticate(token, time.Now())
	if !ok {
		reject(w, 401, "invalid credentials")
		return
	}
	if r.URL.Path == "/api/reports/compliance" {
		if !c.Has("admin") {
			reject(w, 403, "permission denied")
			return
		}
		if r.Method != "GET" {
			w.Header().Set("Allow", "GET")
			reject(w, 405, "wrong method")
			return
		}
		s.compliance(w, r, d)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/api/version" {
		respond(w, 200, map[string]int64{"version": d.Version})
		return
	}
	if r.Method == "GET" && r.URL.Path == "/api/notifications" {
		respond(w, 200, d.notifications(c.Has("owner")))
		return
	}
	view := func() {
		state := d.State
		now := s.now()
		state.Devices = []json.RawMessage{}
		for _, device := range d.Fleet {
			dev := *device
			if !dev.freshAt(now) {
				dev.Status = "unknown"
			}
			b, _ := json.Marshal(dev)
			state.Devices = append(state.Devices, b)
		}
		if !c.Has("owner") {
			state.Audit = slices.Clone(d.Audit)
			for i := range state.Audit {
				state.Audit[i] = state.Audit[i].redacted()
			}
		}
		var options *integrationView
		var accounts []accountView
		var currentUser string
		if c.Has("owner") {
			options = s.options(d)
			accounts = d.accountViews()
			currentUser = c.Actor
		}
		var packageIDs *[]string
		if c.Has("admin") {
			ids := make([]string, 0, len(d.Packages))
			for id, pkg := range d.Packages {
				if id != "" && len(pkg) > 0 {
					ids = append(ids, id)
				}
			}
			slices.Sort(ids)
			packageIDs = &ids
		}
		var checked *time.Time
		if check := s.lastCheck.Load(); check != nil && d.Active != nil && check.id == d.Active.ID && check.version == d.Version {
			checked = &check.at
		}
		respond(w, 200, struct {
			State
			SchedulerCheckedAt *time.Time       `json:"schedulerCheckedAt,omitempty"`
			ServerTime         time.Time        `json:"serverTime"`
			PackageIDs         *[]string        `json:"packageIds,omitempty"`
			Integrations       *integrationView `json:"integrations,omitempty"`
			Roles              []string         `json:"roles"`
			Accounts           []accountView    `json:"accounts,omitempty"`
			CurrentUser        string           `json:"currentUser,omitempty"`
		}{state, checked, now, packageIDs, options, c.Roles, accounts, currentUser})
	}
	if r.URL.Path == "/api/notification-routes" {
		if !c.Has("owner") {
			reject(w, 403, "permission denied")
			return
		}
		s.notificationRoutes(w, r, d, c.Actor, view)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/api/package" {
		if !c.Has("admin") {
			reject(w, 403, "permission denied")
			return
		}
		id := r.URL.Query().Get("id")
		pkg := d.Packages[id]
		if len(pkg) == 0 {
			reject(w, 404, "no signed package")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(pkg)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/api/state" {
		view()
		return
	}
	if r.Method != "POST" {
		reject(w, 404, "unknown API route")
		return
	}
	if r.URL.Path == "/api/devices/membership" {
		if !c.Has("admin") {
			reject(w, 403, "permission denied")
			return
		}
		var change membershipChange
		if !decode(w, r, &change) {
			return
		}
		if change.Version != d.Version {
			reject(w, 409, "workspace changed, reload before submitting")
			return
		}
		if err := d.changeMembership(c.Actor, change); err != nil {
			reject(w, 400, err.Error())
			return
		}
		if s.commit(w, r, d) {
			view()
		}
		return
	}
	var in changeRequest
	if !decode(w, r, &in) {
		return
	}
	if r.URL.Path == "/api/logout" {
		d.Tokens.Revoke(c.ID)
		d.Record(c.Actor, "logout", c.ID)
		if s.commit(w, r, d) {
			respond(w, 200, map[string]bool{"ok": true})
		}
		return
	}
	if in.Version != d.Version {
		reject(w, 409, "workspace changed, reload before submitting")
		return
	}
	forbidden := func() { reject(w, 403, "permission denied") }
	switch r.URL.Path {
	case "/api/revoke-device":
		if !c.Has("admin") {
			forbidden()
			return
		}
		if !d.revokeDevice(in.ID) {
			reject(w, 404, "device token not found")
			return
		}
		d.Record(c.Actor, "revoke device", in.ID)
	case "/api/enroll":
		if !c.Has("admin") {
			forbidden()
			return
		}
		secret, ok := d.enroll(in.ID, in.Target)
		if !ok {
			reject(w, 400, "invalid device")
			return
		}
		d.Record(c.Actor, "enroll", in.ID)
		if s.commit(w, r, d) {
			respond(w, 200, map[string]string{"token": secret})
		}
		return
	case "/api/schedule/cancel":
		if !c.Has("approver") {
			forbidden()
			return
		}
		p := d.Progress
		if d.Active == nil || d.Active.ID != in.ID || p.terminal() || p.Schedule == nil || !p.hasNext() || gate(p.Schedule, s.now()) == "expired" {
			reject(w, 409, "no pending schedule for this revision")
			return
		}
		p.Status = "cancelled"
		p.LastEvaluatedAt = s.now()
		p.PendingIndex = nil
		d.Record(c.Actor, "schedule cancelled", in.ID)
	case "/api/advance":
		if !c.Has("approver") {
			forbidden()
			return
		}
		if d.Active == nil || d.Active.ID != in.ID || !s.evaluate(d, true) {
			reject(w, 409, "stage not ready")
			return
		}
		d.Record(c.Actor, "evaluate stage", in.ID)
	case "/api/drafts", "/api/preview":
		if !c.Has("editor") && !c.Has("admin") {
			forbidden()
			return
		}
		if in.Target == "" {
			reject(w, 400, "target required")
			return
		}
		files, err := policy.Files([]byte(in.YAML), in.Target)
		if err != nil {
			reject(w, 400, err.Error())
			return
		}
		rev := Revision{YAML: in.YAML, Target: in.Target, Rendered: string(files["managed-settings.json"]), Rollout: in.Rollout, Mode: d.Mode, Base: d.Version, Renderer: "v1", Status: "pending", Sequence: int64(len(d.History)) + 1}
		rev.Assets = map[string]string{}
		for name, content := range files {
			if name != "managed-settings.json" {
				rev.Assets[name] = string(content)
			}
		}
		if err := d.freezeRolloutAt(&rev, s.now()); err != nil {
			reject(w, 400, err.Error())
			return
		}
		frozen, err := json.Marshal(struct {
			Workspace string
			Revision  Revision
		}{d.Workspace, rev})
		if err != nil {
			reject(w, 400, "invalid revision")
			return
		}
		digest := sha256.Sum256(frozen)
		rev.ID = hex.EncodeToString(digest[:])
		if r.URL.Path == "/api/preview" {
			respond(w, 200, struct {
				Revision          Revision `json:"revision"`
				SigningConfigured bool     `json:"signingConfigured"`
			}{rev, len(s.SigningKey) == ed25519.PrivateKeySize})
			return
		}
		d.Candidate = &rev
		d.Record(c.Actor, "draft", rev.ID)
	case "/api/integrations":
		if !c.Has("owner") {
			forbidden()
			return
		}
		cfg := in.Integrations
		if cfg == nil || (cfg.Git != "" && s.verifier(cfg.Git) == nil) || (cfg.Metrics != "" && s.exporter(cfg.Metrics) == nil) || (cfg.SSO && s.SSO == nil) {
			reject(w, 400, "select provisioned integrations")
			return
		}
		if cfg.Git == "" && d.Mode == "git" {
			reject(w, 400, "switch to dashboard approval before disabling GitHub")
			return
		}
		previous := s.selection(d)
		if previous.Git != cfg.Git && d.Mode == "git" {
			d.Candidate = nil
		}
		d.Selected = cfg
		d.Record(c.Actor, "integrations", "git="+cfg.Git+",metrics="+cfg.Metrics+",sso="+map[bool]string{true: "on", false: "off"}[cfg.SSO])
	case "/api/settings":
		if !c.Has("owner") {
			forbidden()
			return
		}
		if in.Mode != "git" && in.Mode != "dashboard" {
			reject(w, 400, "unknown mode")
			return
		}
		if d.Mode != in.Mode {
			d.Candidate = nil
			d.Mode = in.Mode
			d.Record(c.Actor, "approval mode", d.Mode)
		}
	case "/api/approve":
		if !c.Has("approver") {
			forbidden()
			return
		}
		if d.Candidate == nil || d.Candidate.ID != in.ID || d.Candidate.Mode != d.Mode {
			reject(w, 409, "candidate changed")
			return
		}
		rev := *d.Candidate
		if d.Mode == "git" {
			verifier := s.verifier(s.selection(d).Git)
			if in.PR < 1 || verifier == nil {
				reject(w, 403, "verified merge required")
				return
			}
			// Verification ran before this document was loaded. The checks
			// above reject any intervening review or authorization change.
			if merged != rev.ID {
				reject(w, 409, "workspace changed, reload before submitting")
				return
			}
			rev.PR = in.PR
		} else if d.Mode != "dashboard" || in.PR != 0 {
			reject(w, 400, "invalid approval route")
			return
		}
		plan, err := d.plan(rev)
		if err != nil {
			reject(w, 422, err.Error())
			return
		}
		if gate(plan.Schedule, s.now()) == "expired" {
			reject(w, 409, errExpired.Error())
			return
		}
		if p := d.Progress; !p.terminal() && (plan.Schedule != nil || p.Schedule != nil) && (d.Active == nil || in.ReplaceActiveID != d.Active.ID) {
			reject(w, 409, "confirm replacement of the active rollout")
			return
		}
		rev.Status = "approved"
		if s.PrepareRelease != nil {
			if err := s.PrepareRelease(ctx, d, rev); err != nil {
				reject(w, 422, "release preparation failed")
				return
			}
		}
		if err := s.prepare(d, rev, plan); err != nil {
			if errors.Is(err, errExpired) {
				reject(w, 409, err.Error())
				return
			}
			reject(w, 422, "cannot sign rollout")
			return
		}
		d.Active = &rev
		d.Candidate = nil
		d.History = append(d.History, rev)
		d.Record(c.Actor, "approve", rev.ID)
	case "/api/accounts/roles":
		if !c.Has("owner") || in.Username == c.Actor {
			forbidden()
			return
		}
		if strings.TrimSpace(in.Username) == "" || !validRoles(in.Roles) {
			reject(w, 400, "username and explicit valid roles required")
			return
		}
		if _, ok := d.Accounts[in.Username]; !ok {
			reject(w, 404, "account not found")
			return
		}
		d.changeRoles(c.Actor, in.Username, in.Roles)
	case "/api/accounts", "/api/tokens":
		if !c.Has("owner") {
			forbidden()
			return
		}
		if len(in.Roles) == 0 {
			reject(w, 400, "roles required")
			return
		}
		if !validRoles(in.Roles) || r.URL.Path == "/api/tokens" && slices.Contains(in.Roles, "owner") {
			reject(w, 400, "invalid role")
			return
		}
		if r.URL.Path == "/api/tokens" {
			id, secret := d.Tokens.Issue("", in.Roles, time.Now().Add(30*24*time.Hour))
			d.Record(c.Actor, "issue token", id)
			if s.commit(w, r, d) {
				respond(w, 200, map[string]any{"id": id, "token": secret, "version": d.Version})
			}
			return
		}
		if !validLogin(in.Username, in.Password) {
			reject(w, 400, "username and password required")
			return
		}
		if _, ok := d.Accounts[in.Username]; ok {
			reject(w, 409, "account exists")
			return
		}
		// The hash was made before the lock was taken. It is missing only if
		// the caller was not yet an owner at that time.
		if hashed == nil {
			reject(w, 409, "workspace changed, reload before submitting")
			return
		}
		if hashed.err != nil {
			reject(w, 400, "invalid password")
			return
		}
		d.Accounts[in.Username] = hashed.account
		d.Record(c.Actor, "create account", in.Username)
	case "/api/revoke":
		if !c.Has("owner") && in.ID != c.ID {
			forbidden()
			return
		}
		if !d.Tokens.Revoke(in.ID) {
			reject(w, 404, "credential not found")
			return
		}
		d.Record(c.Actor, "revoke", in.ID)
	default:
		reject(w, 404, "unknown API route")
		return
	}
	if s.commit(w, r, d) {
		view()
	}
}

func (s *Server) session(w http.ResponseWriter, r *http.Request, d *Document, username string, roles []string) {
	now := time.Now()
	for key, c := range d.Tokens {
		if !now.Before(c.Expires) {
			delete(d.Tokens, key)
		}
	}
	id, token := d.Tokens.Issue(username, roles, now.Add(12*time.Hour))
	d.Record(username, "login", id)
	if s.commit(w, r, d) {
		respond(w, 200, map[string]string{"token": token, "id": id})
	}
}
