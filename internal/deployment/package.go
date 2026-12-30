// Package deployment signs and installs complete workspace releases.
package deployment

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"regexp"
	"runtime"
	"strings"
)

const MaxBundle = 16 << 20
const settings = "managed-settings.json"

type Manifest struct {
	Workspace string            `json:"workspace"`
	Target    string            `json:"target"`
	Sequence  int64             `json:"sequence"`
	ID        string            `json:"id"`
	Files     map[string][]byte `json:"files"`
}

type envelope struct {
	Manifest  json.RawMessage `json:"manifest"`
	Signature []byte          `json:"signature"`
}

func Target() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}
	return runtime.GOOS
}

var agentName = regexp.MustCompile(`^\.claude/agents/([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)\.md$`)
var reserved = regexp.MustCompile(`^(con|prn|aux|nul|com[1-9]|lpt[1-9])$`)

func validPath(path string) bool {
	if path == settings {
		return true
	}
	parts := agentName.FindStringSubmatch(path)
	return parts != nil && !reserved.MatchString(parts[1])
}

func (m Manifest) valid() bool {
	if strings.TrimSpace(m.Workspace) == "" || strings.TrimSpace(m.ID) == "" || m.Sequence < 1 || len(m.Files) > 256 {
		return false
	}
	switch m.Target {
	case "macos", "linux", "windows":
	default:
		return false
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(m.Files[settings], &obj) != nil || obj == nil {
		return false
	}
	for p, b := range m.Files {
		if !validPath(p) || b == nil {
			return false
		}
	}
	return true
}

// Sign covers the complete payload, including every file name and byte.
func Sign(m Manifest, key ed25519.PrivateKey) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize || !m.valid() {
		return nil, errors.New("invalid signing key or manifest")
	}
	payload, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(envelope{payload, ed25519.Sign(key, payload)})
	if len(b) > MaxBundle {
		return nil, errors.New("bundle too large")
	}
	return b, err
}

func (e Endpoint) Authenticate(b []byte) (Manifest, error) {
	var env envelope
	var m Manifest
	if len(e.Public) != ed25519.PublicKeySize || len(b) > MaxBundle || json.Unmarshal(b, &env) != nil || !ed25519.Verify(e.Public, env.Manifest, env.Signature) || json.Unmarshal(env.Manifest, &m) != nil || !m.valid() || m.Workspace != e.Workspace || m.Target != Target() {
		return Manifest{}, errors.New("invalid signature, manifest or deployment scope")
	}
	return m, nil
}

func (e Endpoint) authenticateStored(b []byte) (Manifest, error) {
	m, err := e.Authenticate(b)
	for _, key := range e.Previous {
		if err == nil {
			break
		}
		e.Public = key
		m, err = e.Authenticate(b)
	}
	return m, err
}
