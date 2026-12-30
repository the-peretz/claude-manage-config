package deployment

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const agentPath = ".claude/agents/review.md"

func fixture(t *testing.T) (Endpoint, Manifest, ed25519.PrivateKey) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(nil)
	must(t, err)
	return Endpoint{Root: t.TempDir(), Workspace: "demo", Public: pub}, Manifest{Workspace: "demo", Target: Target(), ID: "v2", Sequence: 2, Files: map[string][]byte{"managed-settings.json": []byte("{}"), agentPath: []byte("review")}}, key
}
func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func signed(t *testing.T, m Manifest, key ed25519.PrivateKey) []byte {
	t.Helper()
	b, e := Sign(m, key)
	must(t, e)
	return b
}
func check(t *testing.T, path, expected string) {
	t.Helper()
	b, e := os.ReadFile(path)
	must(t, e)
	if string(b) != expected {
		t.Fatalf("wrong content at %s", path)
	}
}
func TestScopeAndSignature(t *testing.T) {
	ep, m, k := fixture(t)
	b := signed(t, m, k)
	_, other, err := ed25519.GenerateKey(nil)
	must(t, err)
	wrong := m
	wrong.Workspace = "other"
	osMismatch := m
	osMismatch.Target = "macos"
	if Target() == "macos" {
		osMismatch.Target = "windows"
	}
	for _, bad := range [][]byte{bytes.Replace(b, []byte("v2"), []byte("v3"), 1), bytes.Replace(b, []byte("e30="), []byte("e10="), 1), signed(t, m, other), signed(t, wrong, k), signed(t, osMismatch, k), nil} {
		if ep.Install(bad) == nil {
			t.Fatal("accepted invalid release")
		}
	}
	entries, err := os.ReadDir(ep.Root)
	must(t, err)
	if len(entries) != 0 {
		t.Fatal("changed root")
	}
	for _, path := range []string{"../a", "/tmp/x", ".claude/agents/con.md", ".claude/agents/../x.md", ".cmc-state"} {
		m.Files[path] = []byte("x")
		if _, err := Sign(m, k); err == nil {
			t.Fatalf("signed %s", path)
		}
		delete(m.Files, path)
	}
}
func TestLifecycle(t *testing.T) {
	ep, m, k := fixture(t)
	settings := filepath.Join(ep.Root, "managed-settings.json")
	agent := filepath.Join(ep.Root, agentPath)
	must(t, os.WriteFile(settings, []byte("original"), 0600))
	must(t, os.WriteFile(filepath.Join(ep.Root, "other"), []byte("untouched"), 0600))
	b := signed(t, m, k)
	must(t, ep.Install(b))
	must(t, ep.Verify())
	check(t, agent, "review")
	must(t, os.WriteFile(settings, []byte("edited"), 0600))
	if !errors.Is(ep.Verify(), ErrDrift) || !errors.Is(ep.Uninstall(), ErrDrift) {
		t.Fatal("ignored drift")
	}
	check(t, settings, "edited")
	must(t, ep.Install(b))
	check(t, settings, "{}")
	delete(m.Files, agentPath)
	if ep.Install(signed(t, m, k)) == nil {
		t.Fatal("sequence reused")
	}
	m.Sequence++
	m.ID = "v3"
	must(t, ep.Install(signed(t, m, k)))
	if _, e := os.Stat(agent); !os.IsNotExist(e) {
		t.Fatal("obsolete agent remains")
	}
	if ep.Install(b) == nil {
		t.Fatal("downgrade")
	}
	must(t, ep.Uninstall())
	check(t, settings, "original")
	check(t, filepath.Join(ep.Root, "other"), "untouched")
	if ep.Install(b) == nil {
		t.Fatal("downgrade after uninstall")
	}
}
func TestRestore(t *testing.T) {
	ep, m, k := fixture(t)
	b := signed(t, m, k)
	must(t, ep.Install(b))
	m.Sequence++
	m.ID = "v3"
	m.Files[agentPath] = []byte("modified")
	m.Files["managed-settings.json"] = []byte("{ }")
	fail := func(root *os.Root, src, dst string) error {
		if dst == "managed-settings.json" {
			return errors.New("fault")
		}
		return root.Rename(src, dst)
	}
	ep.rename = fail
	if err := ep.Install(signed(t, m, k)); err == nil || errors.Is(err, ErrRestore) {
		t.Fatalf("expected apply failure, got %v", err)
	}
	must(t, ep.Verify())
	check(t, filepath.Join(ep.Root, agentPath), "review")
}
func TestRejectLink(t *testing.T) {
	ep, m, k := fixture(t)
	if err := os.Symlink(t.TempDir(), filepath.Join(ep.Root, ".claude")); err != nil {
		t.Skip(err)
	}
	if ep.Install(signed(t, m, k)) == nil {
		t.Fatal("followed link")
	}
}

func TestReadBackFailure(t *testing.T) {
	ep, m, k := fixture(t)
	ep.rename = func(r *os.Root, src, dst string) error {
		if dst == settings {
			return nil
		}
		return r.Rename(src, dst)
	}
	if ep.Install(signed(t, m, k)) == nil {
		t.Fatal("accepted missing write")
	}
	if _, err := os.Stat(filepath.Join(ep.Root, agentPath)); !os.IsNotExist(err) {
		t.Fatal("partial update")
	}
}

func TestRetainFailedRestoration(t *testing.T) {
	ep, m, k := fixture(t)
	path := filepath.Join(ep.Root, settings)
	must(t, os.WriteFile(path, []byte("initial"), 0600))
	calls := 0
	ep.rename = func(r *os.Root, src, dst string) error {
		calls++
		if calls > 2 {
			return errors.New("fault")
		}
		return r.Rename(src, dst)
	}
	if err := ep.Install(signed(t, m, k)); !errors.Is(err, ErrRestore) {
		t.Fatalf("expected restoration error, got %v", err)
	}
	copies, err := filepath.Glob(filepath.Join(ep.Root, ".cmc-*"))
	must(t, err)
	for _, p := range copies {
		b, _ := os.ReadFile(p)
		if string(b) == "initial" {
			return
		}
	}
	t.Fatal("lost recovery copy")
}

func TestRestart(t *testing.T) {
	ep, m, k := fixture(t)
	b := signed(t, m, k)
	must(t, ep.Install(b))
	m.Sequence++
	m.ID = "v3"
	m.Files[agentPath] = []byte("updated")
	ep.rename = func(root *os.Root, src, dst string) error {
		if dst == settings {
			panic("simulated interruption")
		}
		return root.Rename(src, dst)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("missing interruption")
			}
		}()
		_ = ep.Install(signed(t, m, k))
	}()
	ep.rename = nil
	check(t, filepath.Join(ep.Root, agentPath), "updated")
	must(t, ep.Verify())
	check(t, filepath.Join(ep.Root, agentPath), "review")
}

func TestKeyRotation(t *testing.T) {
	ep, m, oldKey := fixture(t)
	oldRelease := signed(t, m, oldKey)
	must(t, ep.Install(oldRelease))

	pub, newKey, err := ed25519.GenerateKey(nil)
	must(t, err)
	strict := ep
	strict.Public = pub
	rotated := strict
	_, unrelated, err := ed25519.GenerateKey(nil)
	must(t, err)
	rotated.Previous = [][]byte{unrelated.Public().(ed25519.PublicKey), ep.Public}

	next := m
	next.ID, next.Sequence = "v3", 3
	newRelease := signed(t, next, newKey)
	if strict.Verify() == nil || strict.Uninstall() == nil || strict.Install(newRelease) == nil {
		t.Fatal("trusted the old record without the previous key")
	}
	must(t, rotated.Verify())
	if rotated.Install(signed(t, next, oldKey)) == nil || rotated.Install(oldRelease) == nil {
		t.Fatal("accepted a new release signed with the previous key")
	}

	// The record stays signed with the old key after removal.
	must(t, rotated.Uninstall())
	if strict.Install(newRelease) == nil {
		t.Fatal("trusted the removed record without the previous key")
	}
	older := m
	older.ID, older.Sequence = "v1", 1
	if rotated.Install(signed(t, older, newKey)) == nil {
		t.Fatal("downgrade")
	}
	must(t, rotated.Install(newRelease))

	// The previous key is no longer needed.
	must(t, strict.Verify())
	must(t, strict.Install(newRelease))
	must(t, strict.Uninstall())
}
