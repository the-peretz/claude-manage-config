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
func (a Account) Check(password string) bool {
	return len(password) <= 72 && bcrypt.CompareHashAndPassword(a.Password, []byte(password)) == nil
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
