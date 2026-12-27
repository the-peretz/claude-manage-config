// Package telemetry exports only fixed event counts. Saturation drops samples.
package telemetry

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type Exporter struct{ queue chan string }

func (e *Exporter) Record(action string) {
	if e == nil {
		return
	}
	switch action {
	case "draft", "approve", "verified", "failed", "restore_failed", "drift", "completed", "automatic recovery":
		select {
		case e.queue <- action:
		default:
		}
	}
}
func New(ctx context.Context, endpoint string) (*Exporter, error) {
	if endpoint == "" {
		return nil, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || u.Hostname() == "" || u.Fragment != "" || u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1")) {
		return nil, errors.New("expected HTTPS or loopback collector URL")
	}
	e := &Exporter{queue: make(chan string, 64)}
	go func() {
		client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		defer client.CloseIdleConnections()
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-e.queue:
				now := time.Now().UnixNano()
				payload := fmt.Sprintf(`{"resourceMetrics":[{"scopeMetrics":[{"scope":{"name":"cmc"},"metrics":[{"name":"cmc.events","sum":{"aggregationTemporality":1,"isMonotonic":true,"dataPoints":[{"attributes":[{"key":"event","value":{"stringValue":%q}}],"startTimeUnixNano":"%d","timeUnixNano":"%d","asInt":"1"}]}}]}]}]}`, event, now-1, now)
				req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewBufferString(payload))
				if err != nil {
					continue
				}
				req.Header.Set("Content-Type", "application/json")
				if res, err := client.Do(req); err == nil {
					res.Body.Close()
				}
			}
		}
	}()
	return e, nil
}
