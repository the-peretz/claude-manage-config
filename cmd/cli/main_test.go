package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestCommands(t *testing.T) {
	dir := t.TempDir()
	write := func(name, rule string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("name: demo\napiVersion: v1\ntargets: [linux]\npermissions: {ask: ["+rule+"]}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	old, newFile, bad := write("old", "one"), write("new", "two"), write("bad", "true")
	const diff = "--- old\n+++ new\n@@ -1,7 +1,7 @@\n {\n   \"permissions\": {\n     \"ask\": [\n-      \"one\"\n+      \"two\"\n     ]\n   }\n }\n"
	for _, tt := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, ""},
		{[]string{"validate", old}, 0, ""},
		{[]string{"validate", old, "more"}, 2, ""},
		{[]string{"validate", filepath.Join(dir, "missing")}, 1, ""},
		{[]string{"validate", bad}, 2, ""},
		{[]string{"render", old}, 2, ""},
		{[]string{"render", old, "--target", ""}, 2, ""},
		{[]string{"render", old, "--target", "macos"}, 2, ""},
		{[]string{"render", old, "--target", "linux"}, 0, "{\n  \"permissions\": {\n    \"ask\": [\n      \"one\"\n    ]\n  }\n}\n"},
		{[]string{"diff", old, bad, "--target", "linux"}, 2, ""},
		{[]string{"diff", old, old, "--target", "linux"}, 0, ""},
		{[]string{"diff", old, newFile, "--target", "linux"}, 0, diff},
	} {
		var out, diag bytes.Buffer
		code := run(tt.args, &out, &diag)
		if code != tt.code || out.String() != tt.want || (diag.Len() > 0) != (tt.code != 0) {
			t.Errorf("%v: %d %q %q", tt.args, code, out.String(), diag.String())
		}
	}
	if run([]string{"render", old, "--target", "linux"}, brokenWriter{}, io.Discard) != 1 {
		t.Error("write failure")
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestManagedDiff(t *testing.T) {
	var out, diag bytes.Buffer
	code := run([]string{"diff", "../../examples/managed.yaml", "../../examples/policy.yaml", "--target", "linux"}, &out, &diag)
	if code != 0 || !bytes.Contains(out.Bytes(), []byte("--- old/.claude/agents/")) {
		t.Fatalf("missing agent deletion: %s %s", out.String(), diag.String())
	}
}
