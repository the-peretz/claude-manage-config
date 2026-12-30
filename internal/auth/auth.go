// Package auth holds private workspace credentials.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var Roles = []string{"owner", "admin", "editor", "approver", "viewer"}

type Account struct {
	Password []byte
	Roles    []string
}

func Local(password string, roles []string) (Account, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return Account{hash, roles}, err
}

// decoy is the hash of a random value that was discarded, at the cost Local uses.
var decoy = []byte("$2a$10$.36AuPDRqAX9unTvCAMJ..T.WaXfcaOjkfeuxC7VF0cjjmXFT.E56")

var compare = bcrypt.CompareHashAndPassword

// Check reports whether password signs in to this account. A missing account
// (the zero value) or a disabled one is compared with decoy, so that the answer
// takes the same work as a wrong password.
func (a Account) Check(password string) bool {
	if len(password) > 72 {
		return false
	}
	hash, enabled := a.Password, len(a.Roles) > 0 && len(a.Password) > 0
	if !enabled {
		hash = decoy
	}
	matched := compare(hash, []byte(password)) == nil
	return matched && enabled
}

type Credential struct {
	ID      string
	Actor   string
	Roles   []string
	Expires time.Time
}

type Tokens map[string]Credential

func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func (t Tokens) Issue(actor string, roles []string, expires time.Time) (string, string) {
	secret := rand.Text()
	id := rand.Text()
	if actor == "" {
		actor = "service/" + id
	}
	t[digest(secret)] = Credential{id, actor, roles, expires}
	return id, secret
}
func (t Tokens) Authenticate(secret string, now time.Time) (Credential, bool) {
	c, ok := t[digest(secret)]
	return c, ok && now.Before(c.Expires)
}
func (t Tokens) Revoke(id string) bool {
	for key, c := range t {
		if c.ID == id {
			delete(t, key)
			return true
		}
	}
	return false
}
func (c Credential) Has(role string) bool { return slices.Contains(c.Roles, role) }
