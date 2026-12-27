package control

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"cmc/internal/storage"
)

// Test the retry contract for independent devices on the same snapshot.
func TestFleetReports(t *testing.T) {
	db, err := storage.Open(t.Context(), filepath.Join(t.TempDir(), "fleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := Server{Store: db, Workspace: "fleet"}
	d := Document{State: State{Workspace: s.Workspace}}
	for i := 1; i <= 500; i++ {
		d.History = append(d.History, Revision{ID: fmt.Sprintf("%064x", i), Sequence: int64(i), Target: "linux", Rendered: "{}", YAML: strings.Repeat("x", 1024)})
	}
	d.Active = &d.History[len(d.History)-1]
	var tokens []string
	for i := range 24 {
		id := fmt.Sprintf("device-%02d", i)
		token, ok := d.enroll(id, "linux")
		if !ok {
			t.Fatal("enrollment failed")
		}
		tokens = append(tokens, token)
		d.Fleet[id].Assigned = d.Active.ID
	}
	if err = s.Save(t.Context(), &d); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(body{"id": d.Active.ID, "sequence": d.Active.Sequence, "status": "verified", "hashes": hashes(d.Active.files())})
	send := func(token string) int {
		req := httptest.NewRequest("POST", "/api/report", bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		return w.Code
	}
	start := time.Now()
	var wg sync.WaitGroup
	slots := make(chan struct{}, 2)
	codes := make([]int, len(tokens))
	for i, token := range tokens {
		slots <- struct{}{}
		wg.Go(func() { defer func() { <-slots }(); codes[i] = send(token) })
	}
	wg.Wait()
	conflicts := 0
	for i, code := range codes {
		if code == 409 {
			conflicts++
			code = send(tokens[i])
		}
		if code != 200 {
			t.Fatalf("device %d got %d", i, code)
		}
	}
	if conflicts > 0 {
		t.Errorf("routine reports on one instance caused %d conflicts", conflicts)
	}
	latest, err := s.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if latest.Generation != 25 || latest.Version != 1 || len(latest.History) != 500 || len(latest.Fleet) != 24 {
		t.Fatal("snapshot lost or invalidated")
	}
	for id, device := range latest.Fleet {
		if device.Status != "verified" {
			t.Errorf("lost %s", id)
		}
	}
	t.Logf("500 revisions, 24 devices, %d initial conflicts, all persisted after retry in %s", conflicts, time.Since(start))
}
