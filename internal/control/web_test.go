package control

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestDashboardCaching(t *testing.T) {
	s := &Server{Web: http.FileServerFS(fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html>")},
		"assets/app.js": {Data: []byte("export {}")},
	})}
	for path, want := range map[string]string{"/": "no-store", "/index.html": "no-store", "/assets/app.js": ""} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code >= 400 || w.Header().Get("Cache-Control") != want {
			t.Error(path, w.Code, w.Header().Get("Cache-Control"))
		}
	}
}
