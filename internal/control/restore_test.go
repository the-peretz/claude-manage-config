package control

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cmc/internal/storage"
)

func TestDriftAfterRestore(t *testing.T) {
	dir := t.TempDir()
	live, backup := filepath.Join(dir, "live.db"), filepath.Join(dir, "backup.db")
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	var s *Server
	var db *storage.Store
	start := func() {
		if db, err = storage.Open(t.Context(), live); err != nil {
			t.Fatal(err)
		}
		s = &Server{Store: db, Workspace: "restore", SigningKey: key}
	}
	copyFile := func(from, to string) {
		db.Close()
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(to, data, 0600); err != nil {
			t.Fatal(err)
		}
		start()
	}
	start()
	defer func() { db.Close() }()
	if err := s.Bootstrap(t.Context(), "owner", password); err != nil {
		t.Fatal(err)
	}
	token := request(t, s, "", "login", credentials, 200)["token"].(string)
	call := func(path string, in body) body {
		t.Helper()
		in["version"] = request(t, s, token, "version", nil, 200)["version"]
		return request(t, s, token, path, in, 200)
	}
	device := call("enroll", body{"id": "a", "target": "linux"})["token"].(string)
	release := func(change string) body {
		t.Helper()
		stage := body{"devices": []string{"a"}, "windowSeconds": 300, "minSuccess": 100}
		draft := call("drafts", body{"target": "linux", "yaml": source + change, "rollout": body{"stages": []any{stage}}})
		call("approve", body{"id": draft["candidate"].(body)["id"]})
		return draft["candidate"].(body)
	}
	verified := func(r body) body {
		return body{"id": r["id"], "sequence": r["sequence"], "status": "verified",
			"hashes": hashes(map[string][]byte{"managed-settings.json": []byte(r["rendered"].(string))})}
	}
	first := release("")
	request(t, s, device, "report", verified(first), 200)
	copyFile(live, backup)
	lost := release("# second\n")
	request(t, s, device, "report", verified(lost), 200)
	copyFile(backup, live)
	release("# third\n")
	current := release("# fourth\n")

	drift := body{"id": current["id"], "sequence": current["sequence"], "status": "drift", "observed": lost["id"]}
	for _, malformed := range []string{"arbitrary", strings.Repeat("A", 64), strings.Repeat("g", 64), strings.Repeat("a", 63)} {
		drift["observed"] = malformed
		request(t, s, device, "report", drift, 409)
	}
	drift["observed"] = lost["id"]
	request(t, s, device, "report", drift, 200)
	d, err := s.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if dev := d.Fleet["a"]; dev.Status != "drift" || dev.Observed != "" {
		t.Fatal(dev)
	}
	request(t, s, device, "report", verified(current), 200)
}
