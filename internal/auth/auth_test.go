package auth

import (
	"bytes"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Every sign-in attempt must do one comparison of the same cost, whether or not
// the account can sign in.
func TestCheckDoesEqualWork(t *testing.T) {
	account, err := Local("a passphrase", []string{"viewer"})
	if err != nil {
		t.Fatal(err)
	}
	disabled := account
	disabled.Roles = nil
	var compared [][]byte
	original := compare
	defer func() { compare = original }()
	compare = func(hash, password []byte) error {
		compared = append(compared, bytes.Clone(hash))
		return original(hash, password)
	}
	for name, tc := range map[string]struct {
		account  Account
		password string
		want     bool
	}{
		"correct":  {account, "a passphrase", true},
		"wrong":    {account, "another", false},
		"missing":  {Account{}, "a passphrase", false},
		"disabled": {disabled, "a passphrase", false},
	} {
		compared = nil
		if got := tc.account.Check(tc.password); got != tc.want {
			t.Error(name, got)
		}
		if len(compared) != 1 {
			t.Fatal(name, "comparisons", len(compared))
		}
		if cost, err := bcrypt.Cost(compared[0]); err != nil || cost != bcrypt.DefaultCost {
			t.Error(name, cost, err)
		}
	}
}
