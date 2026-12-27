package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSubmit(t *testing.T) {
	sent := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Error("missing token")
		}
		switch r.URL.Path {
		case "/api/version":
			w.Write([]byte(`{"version":12}`))
		case "/api/drafts":
			var req struct {
				Version      int
				YAML, Target string
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Version != 12 || req.Target != "linux" || req.YAML == "" {
				t.Error("bad draft")
			}
			sent = true
			w.Write([]byte("{}"))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	t.Setenv("CMC_TOKEN", "test-secret")
	for _, url := range []string{"http://invalid.example", srv.URL} {
		t.Setenv("CMC_URL", url)
		var out, diag bytes.Buffer
		code := run([]string{"submit", "../../examples/policy.yaml", "--target", "linux"}, &out, &diag)
		if (code == 0) != (url == srv.URL) || bytes.Contains(diag.Bytes(), []byte("test-secret")) {
			t.Fatalf("%d %s", code, diag.String())
		}
	}
	if !sent {
		t.Fatal("no draft")
	}
}
