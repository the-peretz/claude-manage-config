package main

import (
	"bytes"
	"cmc/internal/deployment"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	usage := errors.New("usage: agent keygen|install|verify|uninstall|poll|run [options]")
	if len(args) == 0 {
		return usage
	}
	cmd := args[0]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	var ep deployment.Endpoint
	var public, private, bundle, server string
	var previous []string
	fs.StringVar(&public, "public", "", "trusted public key file")
	if cmd == "keygen" {
		fs.StringVar(&private, "private", "", "new signing key file")
	} else {
		fs.StringVar(&ep.Root, "root", "", "trusted installation directory")
		fs.StringVar(&ep.Workspace, "workspace", "", "workspace ID")
		fs.Func("previous", "earlier public key file, used only to check the installed release (repeatable)", func(name string) error {
			previous = append(previous, name)
			return nil
		})
	}
	switch cmd {
	case "install":
		fs.StringVar(&bundle, "bundle", "", "signed release file")
	case "run", "poll":
		fs.StringVar(&server, "server", "", "service origin")
	case "keygen", "verify", "uninstall":
	default:
		return usage
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 || public == "" {
		return usage
	}
	if cmd == "keygen" {
		if private == "" {
			return usage
		}
		return keygen(private, public)
	}
	if ep.Root == "" || ep.Workspace == "" {
		return usage
	}
	var err error
	if ep.Public, err = readPublicKey(public); err != nil {
		return err
	}
	for _, name := range previous {
		key, err := readPublicKey(name)
		if err != nil {
			return fmt.Errorf("previous key: %w", err)
		}
		ep.Previous = append(ep.Previous, key)
	}
	if warning := rootWarning(ep.Root); warning != "" {
		fmt.Fprintln(os.Stderr, warning)
	}
	switch cmd {
	case "verify":
		return ep.Verify()
	case "uninstall":
		return ep.Uninstall()
	case "install":
		if bundle == "" {
			return usage
		}
		f, err := os.Open(bundle)
		if err != nil {
			return err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, deployment.MaxBundle+1))
		if err != nil {
			return err
		}
		return ep.Install(b)
	}
	server = strings.TrimSuffix(server, "/")
	token := os.Getenv("CMC_DEVICE_TOKEN")
	if !validServer(server) || strings.TrimSpace(token) == "" {
		return errors.New("require HTTPS server origin (HTTP allowed on loopback) and CMC_DEVICE_TOKEN")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := deviceClient{server, token, &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	defer client.http.CloseIdleConnections()
	backoff := time.Second
	for {
		err = client.poll(ctx, ep)
		if cmd == "poll" {
			return err
		}
		delay := time.Minute
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			delay = backoff
			backoff = min(2*backoff, 5*time.Minute)
		} else {
			backoff = time.Second
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
}

func readPublicKey(name string) ([]byte, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("invalid public key")
	}
	return key, nil
}

// The root belongs to the operator, so the agent warns and leaves its mode alone.
func rootWarning(root string) string {
	info, err := os.Stat(root)
	if runtime.GOOS == "windows" || err != nil || info.Mode()&0001 != 0 {
		return ""
	}
	return fmt.Sprintf("warning: other users cannot enter %s, so they cannot read the managed files", root)
}

func keygen(private, public string) error {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	write := func(name string, b []byte) error {
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(f, base64.StdEncoding.EncodeToString(b))
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(name)
		}
		return err
	}
	if err = write(private, priv); err != nil {
		return err
	}
	if err = write(public, pub); err != nil {
		os.Remove(private)
	}
	return err
}

func validServer(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}

type deviceClient struct {
	origin, token string
	http          *http.Client
}

func (c deviceClient) request(ctx context.Context, method, path string, b []byte) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, method, c.origin+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+c.token)
	if b != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(r)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == 204 {
		return nil, nil
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("%s returned HTTP %d", path, res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, deployment.MaxBundle+1))
}

func (c deviceClient) poll(ctx context.Context, ep deployment.Endpoint) error {
	recoveryErr := ep.Recover()
	// A concurrent agent command is not a device failure. Report nothing and
	// let the caller try again.
	if errors.Is(recoveryErr, deployment.ErrBusy) {
		return recoveryErr
	}
	b, err := c.request(ctx, http.MethodGet, "/api/assignment", nil)
	if err != nil || b == nil {
		return errors.Join(recoveryErr, err)
	}
	m, err := ep.Authenticate(b)
	if err != nil {
		return errors.Join(recoveryErr, err)
	}
	report := func(status, observed string, hashes map[string]string) error {
		fields := map[string]any{"id": m.ID, "sequence": m.Sequence, "status": status}
		if observed != "" {
			fields["observed"] = observed
		}
		if hashes != nil {
			fields["hashes"] = hashes
		}
		body, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		_, err = c.request(ctx, http.MethodPost, "/api/report", body)
		return err
	}
	failure := func(err error) string {
		if errors.Is(err, deployment.ErrRestore) {
			return "restore_failed"
		}
		return "failed"
	}
	if recoveryErr != nil {
		return errors.Join(recoveryErr, report(failure(recoveryErr), "", nil))
	}
	var driftErr error
	hashes, err := ep.Reconcile(b, func(observed string) error {
		driftErr = report("drift", observed, nil)
		return driftErr
	})
	if driftErr != nil {
		return driftErr
	}
	if errors.Is(err, deployment.ErrBusy) {
		return err
	}

	status := "verified"
	if err != nil {
		status = failure(err)
	}
	return errors.Join(err, report(status, "", hashes))
}
