package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"

	"cmc/internal/auth"
)

// accessIndex is what is needed to turn a request away without reading the
// workspace. It reflects one storage generation and is never changed. It can
// refuse only while that generation is current; an accepted credential is always
// checked again on the loaded document.
type accessIndex struct {
	generation int64
	sessions   map[string]time.Time    // token digest to expiry
	devices    map[string]bool         // device token digest
	accounts   map[string]auth.Account // enabled accounts only
	sso        bool
}

func (s *Server) indexOf(d *Document) *accessIndex {
	x := &accessIndex{
		generation: d.Generation,
		sessions:   make(map[string]time.Time, len(d.Tokens)),
		devices:    make(map[string]bool, len(d.DeviceTokens)),
		accounts:   make(map[string]auth.Account, len(d.Accounts)),
		sso:        s.selection(d).SSO,
	}
	for digest, c := range d.Tokens {
		x.sessions[digest] = c.Expires
	}
	for digest := range d.DeviceTokens {
		x.devices[digest] = true
	}
	for name, account := range d.Accounts {
		if len(account.Roles) > 0 {
			x.accounts[name] = account
		}
	}
	return x
}

// publish keeps the index current after this instance saves.
func (s *Server) publish(x *accessIndex) {
	for {
		old := s.index.Load()
		if old != nil && old.generation >= x.generation || s.index.CompareAndSwap(old, x) {
			return
		}
	}
}

// currentAccess returns an index at least as new as the stored workspace,
// reading the workspace only if it has changed. Concurrent callers share a read.
func (s *Server) currentAccess(ctx context.Context) (*accessIndex, error) {
	seen := s.index.Load()
	version, err := s.Store.Version(ctx, s.Workspace)
	if err != nil {
		return nil, err
	}
	if seen != nil && seen.generation == version {
		return seen, nil
	}
	s.indexing.Lock()
	defer s.indexing.Unlock()
	if x := s.index.Load(); x != seen && x.generation >= version {
		return x, nil
	}
	d, err := s.Load(ctx)
	if err != nil {
		return nil, err
	}
	// Replace even a newer index, which a restored database can leave behind.
	x := s.indexOf(d)
	s.index.Store(x)
	return x, nil
}

func (x *accessIndex) knows(digest string, device bool) bool {
	if device {
		return x.devices[digest]
	}
	expires, ok := x.sessions[digest]
	return ok && time.Now().Before(expires)
}

// admit refuses a credential that the current workspace does not hold, with the
// response that the check on the loaded document would give.
func (s *Server) admit(w http.ResponseWriter, r *http.Request, token string, device bool) bool {
	sum := sha256.Sum256([]byte(token))
	digest := hex.EncodeToString(sum[:])
	if x := s.index.Load(); x != nil && x.knows(digest, device) {
		return true
	}
	x, err := s.currentAccess(r.Context())
	switch {
	case err != nil:
		reject(w, 500, "cannot load workspace")
	case x.knows(digest, device):
		return true
	case device:
		reject(w, 401, "unknown device")
	default:
		reject(w, 401, "invalid credentials")
	}
	return false
}
