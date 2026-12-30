package control

import (
	"bytes"
	"context"
	"io"
	"math/rand/v2"
	"net/http"
	"time"
)

// A save only conflicts when another server instance writes the same workspace.
const saveAttempts = 10

// retryStep scales the random wait before a retry, so that instances which
// collided are unlikely to collide again.
const retryStep = 10 * time.Millisecond

// update runs change on a freshly loaded document under the write lock. A change
// whose save loses against another writer runs again on a new load, so it must
// keep every effect inside the document or overwrite it on each run. Changes
// that carry a review version reject the new document if that version moved.
// The lock is free while a retry waits. A cancelled context ends the retries and
// leaves the outcome of the last run.
func (s *Server) update(ctx context.Context, change func(*Document)) error {
	if s.beforeWrite != nil {
		s.beforeWrite()
	}
	for attempt := 1; ; attempt++ {
		conflicted, err := s.attempt(ctx, change)
		if err != nil || !conflicted || attempt == saveAttempts {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(rand.N(time.Duration(attempt) * retryStep)):
		}
	}
}

// attempt loads and changes the document once. It reports whether the save lost
// against another writer.
func (s *Server) attempt(ctx context.Context, change func(*Document)) (bool, error) {
	s.writes.Lock()
	defer s.writes.Unlock()
	d, err := s.Load(ctx)
	if err != nil {
		return false, err
	}
	if s.afterLoad != nil {
		s.afterLoad()
	}
	change(d)
	return d.conflicted, nil
}

// apply is update for a request. The response is held in memory and sent after
// the lock is released, so a slow reader never holds up other writes.
func (s *Server) apply(w http.ResponseWriter, r *http.Request, rewind func(), handle func(http.ResponseWriter, *Document)) {
	var out response
	err := s.update(r.Context(), func(d *Document) {
		out = response{header: http.Header{}, status: http.StatusOK}
		rewind()
		handle(&out, d)
	})
	if err != nil {
		reject(w, 500, "cannot load workspace")
		return
	}
	for name, values := range out.header {
		w.Header()[name] = values
	}
	w.WriteHeader(out.status)
	if out.body.Len() > 0 {
		w.Write(out.body.Bytes())
	}
}

type response struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *response) Header() http.Header         { return r.header }
func (r *response) WriteHeader(status int)      { r.status = status }
func (r *response) Write(p []byte) (int, error) { return r.body.Write(p) }

type failedRead struct{ err error }

func (f failedRead) Read([]byte) (int, error) { return 0, f.err }

// bufferBody receives a POST body within the request limit. The returned
// function makes it readable again from the start, including any read error,
// so that handlers reject it exactly as they would have while receiving it.
func bufferBody(w http.ResponseWriter, r *http.Request) (rewind func()) {
	if r.Method != "POST" {
		return func() {}
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	rewind = func() {
		var body io.Reader = bytes.NewReader(data)
		if err != nil {
			body = io.MultiReader(body, failedRead{err})
		}
		r.Body = io.NopCloser(body)
	}
	rewind()
	return rewind
}
