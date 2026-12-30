package integrations

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var notificationLabel = regexp.MustCompile("^[a-z0-9-]{1,48}$")
var invalidDestination = errors.New("invalid notification profile")

type Destination struct {
	provider, label, endpoint, token string
	transport                        http.RoundTripper
}

func NewDestination(provider, label, endpoint, token string) (*Destination, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.Contains(endpoint, "#") || !notificationLabel.MatchString(label) {
		return nil, invalidDestination
	}
	if port := u.Port(); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 {
			return nil, invalidDestination
		}
	}
	switch provider {
	case "slack", "teams":
		if token != "" {
			return nil, invalidDestination
		}
	case "webhook":
		if strings.IndexFunc(token, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
			return nil, invalidDestination
		}
	default:
		return nil, invalidDestination
	}
	if ip, e := netip.ParseAddr(u.Hostname()); e == nil && !publicAddress(ip) {
		return nil, invalidDestination
	}
	// Check the actual dial target after DNS resolution on every connection.
	// This transport cannot inherit a proxy or follow a provider redirect.
	dialer := net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		addr, e := netip.ParseAddrPort(address)
		if e != nil || !publicAddress(addr.Addr()) {
			return invalidDestination
		}
		return nil
	}}
	return &Destination{provider, label, endpoint, token, &http.Transport{
		DialContext:            dialer.DialContext,
		TLSHandshakeTimeout:    5 * time.Second,
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 32768,
	}}, nil
}

var specialNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("168.63.129.16/32"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}

func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range specialNetworks {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func (d *Destination) Type() string { return d.provider }
func (d *Destination) Binding() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(d.provider+"\x00"+d.label+"\x00"+d.endpoint)))
}

type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
	Wrap bool   `json:"wrap"`
}
type card struct {
	Type    string      `json:"type"`
	Version string      `json:"version"`
	Body    []textBlock `json:"body"`
}
type attachment struct {
	ContentType string `json:"contentType"`
	Content     card   `json:"content"`
}

func (d *Destination) payload(action string, seq, occurred int64) (any, string) {
	if d.provider == "webhook" {
		// A restored database can reuse audit sequences, so include the event time.
		id := fmt.Sprintf("%s-%d-%d", d.label, seq, occurred)
		return struct {
			Schema string    `json:"schema"`
			ID     string    `json:"eventId"`
			Action string    `json:"action"`
			At     time.Time `json:"at"`
		}{"cmc.event.v1", id, action, time.Unix(occurred, 0).UTC()}, id
	}
	label := strings.ToUpper(d.label[:1]) + d.label[1:]
	text := fmt.Sprintf("CMC · %s · Rollout %s · Event %d", label, strings.ReplaceAll(action, "_", " "), seq)
	if d.provider == "slack" {
		return struct {
			Text string `json:"text"`
		}{text}, ""
	}
	return struct {
		Type        string       `json:"type"`
		Attachments []attachment `json:"attachments"`
	}{"message", []attachment{{"application/vnd.microsoft.card.adaptive", card{"AdaptiveCard", "1.2", []textBlock{{"TextBlock", text, true}}}}}}, ""
}

// Delivery never carries provider text, URLs or underlying transport errors.
type Delivery struct {
	Failure    string
	Retry      bool
	RetryAfter string
}

func (d *Destination) Send(ctx context.Context, action string, seq, occurred int64) Delivery {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	payload, key := d.payload(action, seq, occurred)
	data, err := json.Marshal(payload)
	if err != nil {
		return Delivery{Failure: "encoding"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, bytes.NewReader(data))
	if err != nil {
		return Delivery{Failure: "configuration"}
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
		if d.token != "" {
			req.Header.Set("Authorization", "Bearer "+d.token)
		}
	}
	res, err := d.transport.RoundTrip(req)
	if err != nil {
		var e net.Error
		if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &e) && e.Timeout() {
			return Delivery{Failure: "timeout", Retry: true}
		}
		// A blocked address or an untrusted certificate needs operator action.
		// Other connection and name resolution failures can clear on their own.
		var certificate *tls.CertificateVerificationError
		return Delivery{Failure: "transport", Retry: !errors.Is(err, invalidDestination) && !errors.As(err, &certificate)}
	}
	res.Body.Close()
	switch code := res.StatusCode; {
	case code >= 200 && code < 300:
		return Delivery{}
	case code == 429:
		return Delivery{Failure: "throttled", Retry: true, RetryAfter: res.Header.Get("Retry-After")}
	case code >= 500 && code < 600:
		return Delivery{Failure: "provider", Retry: true, RetryAfter: res.Header.Get("Retry-After")}
	case code == 401 || code == 403:
		return Delivery{Failure: "credentials"}
	case code >= 300 && code < 400:
		return Delivery{Failure: "redirect"}
	default:
		return Delivery{Failure: "rejected"}
	}
}
