package identity

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const origin = "https://console.example"

func begin(t *testing.T, m *Manager, provider string) (url.Values, *http.Cookie) {
	t.Helper()
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", origin+"/api/sso/start?provider="+provider, nil))
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body)
	}
	u, err := w.Result().Location()
	if err != nil {
		t.Fatal(err)
	}
	c := w.Result().Cookies()[0]
	if !c.Secure || !c.HttpOnly {
		t.Fatal(c)
	}
	return u.Query(), c
}

func finish(t *testing.T, m *Manager, r *http.Request, c *http.Cookie, success bool) {
	t.Helper()
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, r)
	if !success {
		if w.Code != 401 {
			t.Fatal(w.Code, w.Body)
		}
		return
	}
	if w.Code != 303 || w.Header().Get("Location") != "/#sso" {
		t.Fatal(w.Code, w.Body)
	}
	exchange := httptest.NewRequest("POST", origin+"/api/sso/exchange", strings.NewReader("{}"))
	exchange.Header.Set("Origin", origin)
	exchange.Header.Set("Content-Type", "application/json")
	for _, cookie := range w.Result().Cookies() {
		if cookie.MaxAge > 0 {
			exchange.AddCookie(cookie)
		}
	}
	exchange.Header.Set("Origin", "https://other.example")
	if m.Exchange(exchange) != "" {
		t.Fatal("cross-origin ticket exchange")
	}
	exchange.Header.Set("Origin", origin)
	if m.Exchange(exchange) != "reviewer" || m.Exchange(exchange) != "" {
		t.Fatal("invalid one-time exchange")
	}
}

func TestOIDC(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Each code picks a separate synthetic token response.
	responses := make(chan string, 1)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/keys" {
			json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Algorithm: "RS256", Use: "sig"}}})
			return
		}
		if r.FormValue("code_verifier") == "" || r.FormValue("redirect_uri") != origin+"/api/sso/oidc" {
			t.Error("missing PKCE or callback")
		}
		select {
		case raw := <-responses:
			json.NewEncoder(w).Encode(map[string]string{"access_token": "access", "id_token": raw})
		default:
			w.WriteHeader(503)
		}
	}))
	defer srv.Close()
	cfg := Config{Origin: origin, OIDC: &OIDC{Issuer: srv.URL, ClientID: "console", ClientSecret: "synthetic", Authorize: srv.URL + "/authorize", Token: srv.URL + "/token", Keys: srv.URL + "/keys", Accounts: map[string]string{"known": "reviewer"}}}
	m, err := newManager(cfg, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []string{"ok", "wrong issuer", "wrong audience", "expired", "nonce", "unmapped", "missing cookie", "wrong cookie", "invalid signature", "wrong host", "expired state", "unavailable"} {
		t.Run(tc, func(t *testing.T) {
			q, c := begin(t, m, "oidc")
			if q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" {
				t.Fatal(q)
			}
			claims := map[string]any{"iss": srv.URL, "aud": "console", "sub": "known", "exp": time.Now().Add(time.Minute).Unix(), "nonce": q.Get("nonce")}
			target := origin + "/api/sso/oidc?code=c&state=" + q.Get("state")
			switch tc {
			case "wrong issuer":
				claims["iss"] = "different"
			case "wrong audience":
				claims["aud"] = "different"
			case "expired":
				claims["exp"] = 0
			case "nonce":
				claims["nonce"] = "different"
			case "unmapped":
				claims["sub"] = "reviewer"
			case "wrong cookie":
				c.Value = rand.Text()
			case "missing cookie":
				c = nil
			case "wrong host":
				target = strings.Replace(target, "console", "other", 1)
			case "expired state":
				m.now = func() time.Time { return time.Now().Add(time.Hour) }
				defer func() { m.now = time.Now }()
			}
			if tc != "unavailable" {
				raw, err := jwt.Signed(signer).Claims(claims).Serialize()
				if err != nil {
					t.Fatal(err)
				}
				if tc == "invalid signature" {
					raw = raw[:strings.LastIndex(raw, ".")+1] + "AAAA"
				}
				responses <- raw
			}
			finish(t, m, httptest.NewRequest("GET", target, nil), c, tc == "ok")
			if tc == "missing cookie" || tc == "wrong cookie" || tc == "wrong host" || tc == "expired state" {
				select {
				case <-responses:
				default:
					t.Fatal("token exchange before state validation")
				}
			}
			if tc == "ok" {
				finish(t, m, httptest.NewRequest("GET", target, nil), c, false)
			}
		})
	}
}
