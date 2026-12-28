package control

import (
	"maps"
	"slices"
	"time"

	"cmc/internal/auth"
)

type accountView struct {
	Username string   `json:"username"`
	Roles    []string `json:"roles"`
}

func (d *Document) accountViews() []accountView {
	accounts := make([]accountView, 0, len(d.Accounts))
	for _, username := range slices.Sorted(maps.Keys(d.Accounts)) {
		accounts = append(accounts, accountView{username, d.Accounts[username].Roles})
	}
	return accounts
}

func validRoles(roles []string) bool {
	if roles == nil {
		return false
	}
	for i, role := range roles {
		if !slices.Contains(auth.Roles, role) || slices.Contains(roles[:i], role) {
			return false
		}
	}
	return true
}

func (d *Document) changeRoles(actor, username string, roles []string) {
	account := d.Accounts[username]
	action := "change roles"
	switch {
	case len(roles) == 0:
		action = "disable account"
	case len(account.Roles) == 0:
		action = "restore account"
	}
	account.Roles = roles
	d.Accounts[username] = account
	for key, credential := range d.Tokens {
		if credential.Actor == username {
			delete(d.Tokens, key)
		}
	}
	d.Record(actor, action, username)
}

func (e Event) redacted() Event {
	e.Actor = "redacted"
	e.ID = ""
	return e
}

type notification struct {
	Sequence int       `json:"sequence"`
	At       time.Time `json:"at"`
	Action   string    `json:"action"`
	Actor    string    `json:"actor"`
	ID       string    `json:"id"`
}

type notificationFeed struct {
	Total  int            `json:"total"`
	Events []notification `json:"events"`
}

var deploymentActions = []string{"scheduled", "schedule cancelled", "schedule expired", "stage assigned", "paused", "awaiting approval", "completed",
	"automatic recovery", "drift", "failed", "restore_failed"}

func (d *Document) notifications(owner bool) notificationFeed {
	const limit = 50
	feed := notificationFeed{Total: len(d.Audit), Events: []notification{}}
	for i := len(d.Audit) - 1; i >= 0 && len(feed.Events) < limit; i-- {
		e := d.Audit[i]
		if slices.Contains(deploymentActions, e.Action) {
			if !owner {
				e = e.redacted()
			}
			feed.Events = append(feed.Events, notification{i + 1, e.At, e.Action, e.Actor, e.ID})
		}
	}
	return feed
}
