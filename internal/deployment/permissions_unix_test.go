//go:build darwin || linux

package deployment

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func mode(t *testing.T, path string, expected os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	must(t, err)
	if info.Mode().Perm() != expected {
		t.Fatalf("%s has mode %o, expected %o", path, info.Mode().Perm(), expected)
	}
}

func TestInstallUnderStrictUmask(t *testing.T) {
	ep, m, k := fixture(t)
	old := syscall.Umask(0077)
	defer syscall.Umask(old)
	must(t, ep.Install(signed(t, m, k)))
	mode(t, filepath.Join(ep.Root, ".claude"), 0755)
	mode(t, filepath.Join(ep.Root, ".claude/agents"), 0755)
	mode(t, filepath.Join(ep.Root, settings), 0644)
	mode(t, filepath.Join(ep.Root, agentPath), 0644)
	must(t, ep.Verify())
}

func TestPermissionDriftRepairsWithoutReport(t *testing.T) {
	ep, m, k := fixture(t)
	b := signed(t, m, k)
	// The root is the operator's choice and is neither drift nor changed.
	must(t, os.Chmod(ep.Root, 0700))
	must(t, ep.Install(b))
	must(t, ep.Verify())
	for _, c := range []struct {
		path             string
		broken, repaired os.FileMode
	}{
		{settings, 0600, 0644},
		{agentPath, 0640, 0644},
		{".claude", 0700, 0755},
		{".claude/agents", 0770, 0775},
		{".claude/agents", 0754, 0755},
	} {
		path := filepath.Join(ep.Root, c.path)
		must(t, os.Chmod(path, c.broken))
		if err := ep.Verify(); !errors.Is(err, ErrDrift) {
			t.Fatalf("%s %o: %v", c.path, c.broken, err)
		}
		hashes, err := ep.Reconcile(b, func(string) error {
			t.Fatalf("%s %o: permission drift was reported", c.path, c.broken)
			return nil
		})
		must(t, err)
		for p, content := range m.Files {
			if expected := fmt.Sprintf("%x", sha256.Sum256(content)); hashes[p] != expected {
				t.Fatalf("%s: hash of %s is %q, expected %q", c.path, p, hashes[p], expected)
			}
		}
		if len(hashes) != len(m.Files) {
			t.Fatalf("%s: unexpected hashes %v", c.path, hashes)
		}
		mode(t, path, c.repaired)
		must(t, ep.Verify())
	}
	mode(t, ep.Root, 0700)
}

func TestUninstallWithPermissionDrift(t *testing.T) {
	ep, m, k := fixture(t)
	path := filepath.Join(ep.Root, settings)
	must(t, os.WriteFile(path, []byte("original"), 0600))
	must(t, ep.Install(signed(t, m, k)))
	must(t, os.Chmod(path, 0600))
	must(t, os.Chmod(filepath.Join(ep.Root, ".claude"), 0700))
	must(t, ep.Uninstall())
	check(t, path, "original")
	mode(t, path, 0600)
}

func TestRestoreKeepsModes(t *testing.T) {
	ep, m, k := fixture(t)
	b := signed(t, m, k)
	must(t, ep.Install(b))
	path := filepath.Join(ep.Root, agentPath)
	must(t, os.Chmod(path, 0600))
	ep.rename = func(root *os.Root, src, dst string) error {
		if dst == settings {
			return errors.New("fault")
		}
		return root.Rename(src, dst)
	}
	if err := ep.Install(b); err == nil || errors.Is(err, ErrRestore) {
		t.Fatalf("expected apply failure, got %v", err)
	}
	mode(t, path, 0600)
}
