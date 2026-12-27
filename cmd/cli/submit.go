package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"
)

func submit(data []byte, target string) error {
	u, err := url.Parse(os.Getenv("CMC_URL"))
	token := os.Getenv("CMC_TOKEN")
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || token == "" ||
		!(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return errors.New("set CMC_TOKEN and a trusted HTTPS or loopback CMC_URL")
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	call := func(method, path string, body io.Reader, result any) error {
		req, err := http.NewRequest(method, u.JoinPath("api", path).String(), body)
		if err != nil {
			return errors.New("invalid endpoint")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return errors.New("management API unavailable")
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("%s failed (HTTP %d)", path, resp.StatusCode)
		}
		if result != nil {
			return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(result)
		}
		return nil
	}
	var state struct{ Version *int64 }
	if err := call("GET", "version", nil, &state); err != nil {
		return err
	}
	if state.Version == nil {
		return errors.New("missing workspace version")
	}
	body, err := json.Marshal(map[string]any{"version": *state.Version, "target": target, "yaml": string(data)})
	if err != nil {
		return err
	}
	return call("POST", "drafts", bytes.NewReader(body), nil)
}
