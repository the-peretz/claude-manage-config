package integrations

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestAlertPayload(t *testing.T) {
	for _, endpoint := range []string{"http://example.org", "https://user@example.org", "https://example.org/#", "https://127.0.0.1", "https://[::1]", "https://169.254.169.254"} {
		if _, err := NewDestination("slack", "ops", endpoint, ""); err == nil {
			t.Fatal(endpoint)
		}
	}
	for _, addr := range []string{"::ffff:10.0.0.1", "fd00::1", "100.100.100.200", "192.168.1.1", "0.0.0.0", "64:ff9b::a00:1"} {
		if publicAddress(netip.MustParseAddr(addr)) {
			t.Fatal(addr)
		}
	}
	if _, err := NewDestination("teams", "ops", "https://example.org", "secret"); err == nil {
		t.Fatal("teams accepted token")
	}
	if _, err := NewDestination("webhook", "ops @everyone", "https://example.org", ""); err == nil {
		t.Fatal("unsafe label")
	}
	const message = "CMC · Operations · Rollout paused · Event 42"
	for _, provider := range []string{"slack", "teams", "webhook"} {
		t.Run(provider, func(t *testing.T) {
			receiver := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, err := io.ReadAll(r.Body)
				if err != nil || r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || !json.Valid(raw) {
					t.Error("invalid request")
				}
				auth, key := r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key")
				if provider != "webhook" && (auth != "" || key != "") {
					t.Error("credential leakage")
				}
				switch provider {
				case "slack":
					if string(raw) != `{"text":"`+message+`"}` {
						t.Error(string(raw))
					}
				case "teams":
					if string(raw) != `{"type":"message","attachments":[{"contentType":"application/vnd.microsoft.card.adaptive","content":{"type":"AdaptiveCard","version":"1.2","body":[{"type":"TextBlock","text":"`+message+`","wrap":true}]}}]}` {
						t.Error(string(raw))
					}
				case "webhook":
					if auth != "Bearer secret" || key != "operations-42-1" || string(raw) != `{"schema":"cmc.event.v1","eventId":"operations-42-1","action":"paused","at":"1970-01-01T00:00:01Z"}` {
						t.Error("wrong webhook payload or headers")
					}
				}
				w.Header().Set("Retry-After", "90")
				w.Header().Set("Location", "/unexpected")
				switch r.URL.Path {
				case "/ok":
					w.WriteHeader(202)
				case "/busy":
					w.WriteHeader(429)
				case "/reject":
					w.WriteHeader(401)
				case "/redirect":
					w.WriteHeader(307)
				case "/unavailable":
					w.WriteHeader(503)
				default:
					t.Error("followed redirect")
				}
				io.WriteString(w, "sensitive provider details")
			}))
			defer receiver.Close()
			var token string
			if provider == "webhook" {
				token = "secret"
			}
			d, err := NewDestination(provider, "operations", "https://example.org", token)
			if err != nil {
				t.Fatal(err)
			}
			d.transport = receiver.Client().Transport
			for path, want := range map[string]Delivery{
				"ok": {}, "busy": {Failure: "throttled", Retry: true, RetryAfter: "90"}, "reject": {Failure: "credentials"}, "redirect": {Failure: "redirect"}, "unavailable": {Failure: "provider", Retry: true, RetryAfter: "90"},
			} {
				d.endpoint = receiver.URL + "/" + path + "?private=secret"
				if got := d.Send(context.Background(), "paused", 42, 1); got != want || strings.Contains(got.Failure, "secret") {
					t.Fatal(got)
				}
			}
			ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
			defer cancel()
			if got := d.Send(ctx, "paused", 42, 1); got.Failure != "timeout" || !got.Retry {
				t.Fatal(got)
			}
		})
	}
}

type failingTransport struct{ err error }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

func TestAlertTransportFailures(t *testing.T) {
	refused, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refused.Close()
	reset, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer reset.Close()
	go func() {
		for {
			conn, err := reset.Accept()
			if err != nil {
				return
			}
			conn.Read(make([]byte, 1))
			conn.(*net.TCPConn).SetLinger(0)
			conn.Close()
		}
	}()
	untrusted := httptest.NewUnstartedServer(http.NotFoundHandler())
	untrusted.Config.ErrorLog = log.New(io.Discard, "", 0)
	untrusted.StartTLS()
	defer untrusted.Close()
	for _, tc := range []struct {
		name, endpoint string
		transport      http.RoundTripper // nil keeps the guarded transport
		retry          bool
	}{
		{"refused", "https://" + refused.Addr().String(), &http.Transport{}, true},
		{"reset", "https://" + reset.Addr().String(), &http.Transport{}, true},
		{"temporary DNS", "https://example.org", failingTransport{&net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "server misbehaving", IsTemporary: true}}}, true},
		{"blocked address", "https://localhost:443", nil, false},
		{"untrusted certificate", untrusted.URL, &http.Transport{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := NewDestination("slack", "ops", "https://example.org", "")
			if err != nil {
				t.Fatal(err)
			}
			d.endpoint = tc.endpoint
			if tc.transport != nil {
				d.transport = tc.transport
			}
			want := Delivery{Failure: "transport", Retry: tc.retry}
			if got := d.Send(context.Background(), "paused", 42, 1); got != want {
				t.Fatal(got)
			}
		})
	}
}

func TestAlertEventID(t *testing.T) {
	d := &Destination{provider: "webhook", label: "operations"}
	_, first := d.payload("paused", 2, 100)
	_, retry := d.payload("paused", 2, 100)
	_, restored := d.payload("failed", 2, 200)
	if first != "operations-2-100" || retry != first || restored == first {
		t.Fatal(first, retry, restored)
	}
}
