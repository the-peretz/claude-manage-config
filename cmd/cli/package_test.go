package main

import (
	"bytes"
	"cmc/internal/deployment"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestOfflinePackage(t *testing.T) {
	pub, key, e := ed25519.GenerateKey(nil)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "sign.key")
	if e = os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(key)), 0600); e != nil {
		t.Fatal(e)
	}
	var out, diag bytes.Buffer
	args := []string{"package", "../../examples/managed.yaml", "--target", deployment.Target(), "--workspace", "isolated", "--sequence", "1", "--key", path}
	if run(args, &out, &diag) != 0 {
		t.Fatal(diag.String())
	}
	dir := t.TempDir()
	release := filepath.Join(dir, "release.json")
	if e = os.WriteFile(release, []byte("earlier release"), 0600); e != nil {
		t.Fatal(e)
	}
	var stdout bytes.Buffer
	if run(append(args, "--out", release), &stdout, &diag) != 0 || stdout.Len() != 0 {
		t.Fatal(diag.String(), stdout.String())
	}
	written, e := os.ReadFile(release)
	if e != nil || !bytes.Equal(written, out.Bytes()) {
		t.Fatalf("--out differs from standard output %v", e)
	}
	// Neither a signing failure nor a failed rename may touch existing files.
	bad := filepath.Join(t.TempDir(), "bad.key")
	if e = os.WriteFile(bad, []byte("not a key"), 0600); e != nil {
		t.Fatal(e)
	}
	failing := append([]string{}, args...)
	failing[len(failing)-1] = bad
	if run(append(failing, "--out", release), &stdout, &diag) == 0 {
		t.Fatal("invalid key accepted")
	}
	if kept, e := os.ReadFile(release); e != nil || !bytes.Equal(kept, written) {
		t.Fatalf("failed run changed the output %v", e)
	}
	if e = os.Mkdir(filepath.Join(dir, "taken"), 0700); e != nil {
		t.Fatal(e)
	}
	if run(append(args, "--out", filepath.Join(dir, "taken")), &stdout, &diag) != 1 {
		t.Fatal("replaced a directory")
	}
	if entries, e := os.ReadDir(dir); e != nil || len(entries) != 2 {
		t.Fatal("temporary file left behind", entries, e)
	}
	ep := deployment.Endpoint{Workspace: "isolated", Public: pub, Root: t.TempDir()}
	m, e := ep.Authenticate(out.Bytes())
	if e != nil || len(m.Files) < 2 {
		t.Fatalf("incomplete package %v", e)
	}
	if e = ep.Install(out.Bytes()); e != nil {
		t.Fatal(e)
	}
	if e = ep.Verify(); e != nil {
		t.Fatal(e)
	}
}

func TestReplaceFileThroughSymlink(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	target, link := filepath.Join(elsewhere, "release.json"), filepath.Join(dir, "current.json")
	if err := os.WriteFile(target, []byte("earlier"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if err := replaceFile(link, []byte("later")); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("replaced the link", err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "later" {
		t.Fatal("target not replaced", string(data), err)
	}
}

func TestReplaceFileRefusesDirectory(t *testing.T) {
	dir := t.TempDir()
	err := replaceFile(dir, []byte("data"))
	if err == nil || err.Error() != "--out must be a regular file; omit it to write to standard output" {
		t.Fatal(err)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatal("directory changed", err)
	}
}
