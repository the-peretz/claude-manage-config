//go:build linux || darwin || freebsd

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestReplaceFileRefusesPipe(t *testing.T) {
	dir := t.TempDir()
	pipe, link := filepath.Join(dir, "pipe"), filepath.Join(dir, "link")
	if err := syscall.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(pipe, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{pipe, link} {
		err := replaceFile(path, []byte("data"))
		if err == nil || err.Error() != "--out must be a regular file; omit it to write to standard output" {
			t.Fatal(path, err)
		}
	}
	if info, err := os.Lstat(pipe); err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatal("pipe changed", err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("link changed", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatal("temporary file left behind", entries, err)
	}
}
