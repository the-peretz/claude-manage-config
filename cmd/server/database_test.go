package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"cmc/internal/storage"
)

func TestProtectDatabase(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, dsn := range []string{"postgres://localhost/cmc", "postgresql://localhost/cmc", "file:cmc.db", ":memory:", ":memory:?_pragma=busy_timeout(1)"} {
		protectDatabase(dsn)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("created a file for a database that has none", entries, err)
	}
	private := func(path string) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		// Windows does not report Unix permission bits.
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatal(path, info.Mode())
		}
	}

	created := filepath.Join(dir, "new.db")
	protectDatabase(created + "?_pragma=busy_timeout(1)")
	private(created)
	db, err := storage.Open(context.Background(), created)
	if err != nil {
		t.Fatal("cannot open the prepared file", err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	private(created)

	existing := []string{"old.db", "old.db-journal", "old.db-wal", "old.db-shm"}
	for _, name := range existing {
		if err := os.WriteFile(name, []byte("kept"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(name, 0644); err != nil {
			t.Fatal(err)
		}
	}
	protectDatabase("old.db")
	for _, name := range existing {
		private(name)
		if data, err := os.ReadFile(name); err != nil || string(data) != "kept" {
			t.Fatal("changed contents", name, err)
		}
	}
}

func TestProtectDatabaseThroughSymlink(t *testing.T) {
	target := filepath.Join(t.TempDir(), "real.db")
	link := filepath.Join(t.TempDir(), "cmc.db")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	private := func(path string) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatal(path, info.Mode())
		}
	}
	protectDatabase(link)
	private(target)
	// Journal files sit beside the target of the link.
	if err := os.WriteFile(target+"-wal", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target+"-wal", 0644); err != nil {
		t.Fatal(err)
	}
	protectDatabase(link)
	private(target + "-wal")
}
