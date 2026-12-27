package telemetry

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExport(t *testing.T) {
	var disabled *Exporter
	disabled.Record("approve")
	c := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		select {
		case c <- string(b):
		default:
		}
		w.WriteHeader(503)
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e, err := New(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	e.Record("sensitive policy text")
	e.Record("approve")
	select {
	case body := <-c:
		if strings.Contains(body, "sensitive") || !strings.Contains(body, "approve") {
			t.Fatal(body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no export")
	}
	for range 10000 {
		e.Record("draft")
	}
}
