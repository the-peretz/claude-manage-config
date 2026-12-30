package identity

import (
	"fmt"
	"testing"
	"time"
)

func TestPendingLimit(t *testing.T) {
	clock := time.Unix(0, 0)
	m := &Manager{now: func() time.Time { return clock }, pending: map[string]flow{}}
	save := func(key, provider string, age time.Duration) bool {
		clock = clock.Add(time.Millisecond)
		return m.save(key, flow{provider: provider, expires: clock.Add(age)})
	}
	has := func(key string) bool { _, ok := m.pending[key]; return ok }

	// A ticket expires before any start, so it would be first by age alone.
	if !save("ticket", "", time.Minute) {
		t.Fatal("ticket refused")
	}
	for i := range 3 * maxPending {
		if !save(fmt.Sprint("start-", i), "oidc", 5*time.Minute) {
			t.Fatal("start refused", i)
		}
	}
	last := 3*maxPending - 1
	oldest := last - (maxPending - 2) // the ticket occupies one place
	if len(m.pending) != maxPending || !has("ticket") || !has(fmt.Sprint("start-", last)) || !has(fmt.Sprint("start-", oldest)) || has(fmt.Sprint("start-", oldest-1)) {
		t.Fatal("did not keep the ticket and the newest starts", len(m.pending))
	}
	// A new ticket also displaces the oldest start.
	if !save("second ticket", "", time.Minute) || !has("ticket") || has(fmt.Sprint("start-", oldest)) {
		t.Fatal("ticket did not displace the oldest start")
	}

	// Expired entries go first, leaving live starts alone.
	clock = clock.Add(2 * time.Minute)
	if !save("next", "oidc", 5*time.Minute) || has("ticket") || has("second ticket") || !has(fmt.Sprint("start-", oldest+1)) {
		t.Fatal("expired entries were not removed first")
	}

	clear(m.pending)
	for i := range maxPending {
		save(fmt.Sprint("ticket-", i), "", time.Hour)
	}
	if save("refused", "oidc", time.Hour) || save("refused ticket", "", time.Hour) || len(m.pending) != maxPending {
		t.Fatal("a ticket was evicted")
	}
}
