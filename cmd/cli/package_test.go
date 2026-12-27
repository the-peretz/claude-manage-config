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
