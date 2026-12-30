// Package identity binds external sign-ins to existing workspace account names.
// A Manager is private to one server and workspace.
package identity

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Origin    string
	Workspace string
	OIDC      *OIDC
	SAML      *SAML
}

type provider interface {
	start(state string, f *flow) (string, error)
	verify(*http.Request, flow) string
}

type flow struct {
	expires                                     time.Time
	provider, browser, nonce, verifier, account string
}

type Manager struct {
	origin    *url.URL
	providers map[string]provider
	now       func() time.Time
	mu        sync.Mutex
	pending   map[string]flow
}

var invalid = errors.New("invalid SSO configuration")

// maxPending bounds the sign-in starts and exchange tickets held in memory.
const maxPending = 4096

func Load(path, workspace string) (*Manager, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var cfg Config
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF || cfg.Workspace != workspace {
		return nil, invalid
	}
	return newManager(cfg, &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})
}

func secureURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && u.RawQuery == "" && !u.ForceQuery
}

func validAccounts(accounts map[string]string) bool {
	for sub, user := range accounts {
		if strings.TrimSpace(sub) == "" || strings.TrimSpace(user) == "" || strings.HasPrefix(user, "service/") {
			return false
		}
	}
	return len(accounts) > 0
}

func newManager(cfg Config, client *http.Client) (*Manager, error) {
	origin, err := url.Parse(cfg.Origin)
	if err != nil || !secureURL(cfg.Origin) || origin.Path != "" || origin.String() != cfg.Origin {
		return nil, invalid
	}
	m := &Manager{origin: origin, now: time.Now, providers: map[string]provider{}, pending: map[string]flow{}}
	if cfg.OIDC != nil {
		p, err := cfg.OIDC.build(cfg.Origin+"/api/sso/oidc", client)
		if err != nil {
			return nil, err
		}
		m.providers["oidc"] = p
	}
	if cfg.SAML != nil {
		p, err := cfg.SAML.build(cfg.Origin + "/api/sso/saml")
		if err != nil {
			return nil, err
		}
		m.providers["saml"] = p
	}
	if len(m.providers) == 0 {
		return nil, invalid
	}
	return m, nil
}

func (m *Manager) Providers() []string {
	out := []string{}
	if m != nil {
		for _, name := range []string{"oidc", "saml"} {
			if m.providers[name] != nil {
				out = append(out, name)
			}
		}
	}
	return out
}

func (m *Manager) save(key string, f flow) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	for id, item := range m.pending {
		if !now.Before(item.expires) {
			delete(m.pending, id)
		}
	}
	if len(m.pending) >= maxPending && !m.evictStart() {
		return false
	}
	m.pending[key] = f
	return true
}

// evictStart drops the oldest unfinished sign-in start, so that abandoned
// starts cannot keep new ones out. Exchange tickets have no provider and are
// kept, since their holders have already authenticated. The caller holds m.mu.
func (m *Manager) evictStart() bool {
	var oldest string
	var expires time.Time
	for id, item := range m.pending {
		if item.provider != "" && (oldest == "" || item.expires.Before(expires)) {
			oldest, expires = id, item.expires
		}
	}
	if oldest == "" {
		return false
	}
	delete(m.pending, oldest)
	return true
}

func (m *Manager) take(key, provider, browser string) (flow, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.pending[key]
	if !ok || f.provider != provider || f.browser != browser || !m.now().Before(f.expires) {
		return flow{}, false
	}
	delete(m.pending, key)
	return f, true
}

const browserCookie = "__Host-cmc-login"
const exchangeCookie = "__Host-cmc-exchange"

func setCookie(w http.ResponseWriter, name, value string, age int, sameSite http.SameSite) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Secure: true, HttpOnly: true, SameSite: sameSite, Path: "/", MaxAge: age})
}

func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if r.Host == m.origin.Host && r.URL.EscapedPath() == r.URL.Path {
		if r.URL.Path == "/api/sso/start" && r.Method == "GET" {
			name := r.URL.Query().Get("provider")
			if p := m.providers[name]; p != nil {
				state := rand.Text()
				f := flow{provider: name, browser: rand.Text(), expires: m.now().Add(5 * time.Minute)}
				if location, err := p.start(state, &f); err == nil && m.save(state, f) {
					setCookie(w, browserCookie, f.browser, 300, http.SameSiteNoneMode)
					http.Redirect(w, r, location, http.StatusSeeOther)
					return
				}
			}
		} else if account := m.callback(w, r); account != "" {
			ticket := rand.Text()
			if m.save(ticket, flow{account: account, expires: m.now().Add(time.Minute)}) {
				setCookie(w, browserCookie, "", -1, http.SameSiteNoneMode)
				setCookie(w, exchangeCookie, ticket, 60, http.SameSiteStrictMode)
				http.Redirect(w, r, "/#sso", http.StatusSeeOther)
				return
			}
		}
	}
	http.Error(w, "sign-in failed", http.StatusUnauthorized)
}

func (m *Manager) callback(w http.ResponseWriter, r *http.Request) string {
	name := strings.TrimPrefix(r.URL.Path, "/api/sso/")
	p := m.providers[name]
	cookie, err := r.Cookie(browserCookie)
	if err != nil || p == nil {
		return ""
	}
	var state string
	switch {
	case name == "oidc" && r.Method == "GET":
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(query["state"]) != 1 || len(query["code"]) != 1 || query.Has("error") {
			return ""
		}
		state = query.Get("state")
	case name == "saml" && r.Method == "POST" && r.URL.RawQuery == "":
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if r.ParseForm() != nil || len(r.PostForm["RelayState"]) != 1 || len(r.PostForm["SAMLResponse"]) != 1 {
			return ""
		}
		state = r.PostForm.Get("RelayState")
	default:
		return ""
	}
	f, ok := m.take(state, name, cookie.Value)
	if !ok {
		return ""
	}
	return p.verify(r, f)
}

// Exchange consumes a callback ticket on a same-origin dashboard request.
func (m *Manager) Exchange(r *http.Request) string {
	c, err := r.Cookie(exchangeCookie)
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || r.Method != "POST" || r.Host != m.origin.Host || r.Header.Get("Origin") != m.origin.String() || typ != "application/json" {
		return ""
	}
	f, _ := m.take(c.Value, "", "")
	return f.account
}
