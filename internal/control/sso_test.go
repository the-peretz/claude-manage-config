package control

import (
	"bytes"
	"compress/flate"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cmc/internal/identity"
	"cmc/internal/storage"

	"github.com/beevik/etree"
	"github.com/crewjam/saml"
)

func TestSAML(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	issuer, _ := url.Parse("https://idp.example/entity")
	idp := &saml.IdentityProvider{Key: key, Certificate: cert, MetadataURL: *issuer}
	const origin = "https://console.example"
	dir := t.TempDir()
	cfg := identity.Config{
		Workspace: "demo", Origin: origin,
		SAML: &identity.SAML{
			Issuer: issuer.String(), EntityID: "urn:console", SSO: "https://idp.example/login",
			Certificate: base64.StdEncoding.EncodeToString(der),
			Accounts:    map[string]string{"known": "reviewer", "orphan": "missing"},
		},
	}
	file := filepath.Join(dir, "sso.json")
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := identity.Load(file, "other"); err == nil {
		t.Fatal("accepted config for another workspace")
	}
	m, err := identity.Load(file, "demo")
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(t.Context(), filepath.Join(dir, "sso.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{Store: db, Workspace: "demo", SSO: m}
	if err := s.Bootstrap(t.Context(), "admin", "local"); err != nil {
		t.Fatal(err)
	}
	token := request(t, s, "", "login", body{"username": "admin", "password": "local"}, 200)["token"].(string)
	state := request(t, s, token, "state", nil, 200)
	request(t, s, token, "accounts", body{"version": state["version"], "username": "reviewer", "password": "local", "roles": []string{"viewer"}}, 200)
	for _, tc := range []string{"ok", "orphan", "audience", "destination", "request", "tampered", "unmapped", "issuer"} {
		t.Run(tc, func(t *testing.T) {
			start := httptest.NewRecorder()
			s.ServeHTTP(start, httptest.NewRequest("GET", origin+"/api/sso/start?provider=saml", nil))
			if start.Code != 303 {
				t.Fatal(start.Code, start.Body)
			}
			redirect, err := start.Result().Location()
			if err != nil {
				t.Fatal(err)
			}
			q := redirect.Query()
			c := start.Result().Cookies()[0]
			data, err := base64.StdEncoding.DecodeString(q.Get("SAMLRequest"))
			if err != nil {
				t.Fatal(err)
			}
			reader := flate.NewReader(bytes.NewReader(data))
			defer reader.Close()
			req := &saml.IdpAuthnRequest{IDP: idp, Now: time.Now(), HTTPRequest: httptest.NewRequest("GET", origin, nil), ServiceProviderMetadata: &saml.EntityDescriptor{EntityID: "urn:console"}, SPSSODescriptor: &saml.SPSSODescriptor{}, ACSEndpoint: &saml.IndexedEndpoint{Location: origin + "/api/sso/saml"}}
			if err := xml.NewDecoder(reader).Decode(&req.Request); err != nil {
				t.Fatal(err)
			}
			session := &saml.Session{NameID: "known", NameIDFormat: string(saml.PersistentNameIDFormat), CreateTime: req.Now, ExpireTime: req.Now.Add(time.Hour)}
			switch tc {
			case "audience":
				req.ServiceProviderMetadata.EntityID = "urn:other"
			case "destination":
				req.ACSEndpoint.Location = origin + "/other"
			case "request":
				req.Request.ID = "other"
			case "orphan":
				session.NameID = "orphan"
			case "unmapped", "tampered":
				session.NameID = "reviewer"
			}
			if err := (saml.DefaultAssertionMaker{}).MakeAssertion(req, session); err != nil {
				t.Fatal(err)
			}
			if tc == "issuer" {
				req.Assertion.Issuer.Value = "urn:other"
			}
			if err := req.MakeResponse(); err != nil {
				t.Fatal(err)
			}
			doc := etree.NewDocument()
			doc.SetRoot(req.ResponseEl)
			raw, err := doc.WriteToBytes()
			if err != nil {
				t.Fatal(err)
			}
			if tc == "tampered" {
				raw = bytes.ReplaceAll(raw, []byte(">reviewer<"), []byte(">known<"))
			}
			form := url.Values{"SAMLResponse": {base64.StdEncoding.EncodeToString(raw)}, "RelayState": {q.Get("RelayState")}}
			r := httptest.NewRequest("POST", origin+"/api/sso/saml", strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.AddCookie(c)
			callback := httptest.NewRecorder()
			s.ServeHTTP(callback, r)
			if tc != "ok" && tc != "orphan" {
				if callback.Code != 401 {
					t.Fatal(callback.Code, callback.Body)
				}
				return
			}
			if callback.Code != 303 || callback.Header().Get("Location") != "/#sso" {
				t.Fatal(callback.Code, callback.Body)
			}
			exchange := func() *httptest.ResponseRecorder {
				post := httptest.NewRequest(http.MethodPost, origin+"/api/sso/exchange", strings.NewReader("{}"))
				post.Header.Set("Origin", origin)
				post.Header.Set("Content-Type", "application/json")
				for _, cookie := range callback.Result().Cookies() {
					if cookie.MaxAge > 0 {
						post.AddCookie(cookie)
					}
				}
				w := httptest.NewRecorder()
				s.ServeHTTP(w, post)
				return w
			}
			if tc == "ok" {
				// Another instance writes first: the exchange is retried and the
				// single-use ticket is still honoured.
				s.afterLoad = func() {
					s.afterLoad = nil
					d, err := s.Load(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					if err := s.Save(t.Context(), d); err != nil {
						t.Fatal(err)
					}
				}
			}
			w := exchange()
			if tc == "orphan" {
				if w.Code != 401 {
					t.Fatal(w.Code, w.Body)
				}
				return
			}
			var out body
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
				t.Fatal(w.Code, w.Body)
			}
			viewer := out["token"].(string)
			current := request(t, s, viewer, "state", nil, 200)
			roles := current["roles"].([]any)
			if len(roles) != 1 || roles[0] != "viewer" {
				t.Fatal(roles)
			}
			request(t, s, viewer, "settings", body{"version": current["version"], "mode": "git"}, 403)
			if exchange().Code != 401 {
				t.Fatal("ticket reused")
			}
		})
	}
}

func TestSSODisabled(t *testing.T) {
	db, err := storage.Open(t.Context(), filepath.Join(t.TempDir(), "local.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{Store: db, Workspace: "demo"}
	if err := s.Bootstrap(t.Context(), "admin", "local"); err != nil {
		t.Fatal(err)
	}
	result := request(t, s, "", "sso/providers", nil, 200)
	if len(result["providers"].([]any)) != 0 {
		t.Fatal(result)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/api/sso/start?provider=oidc", nil))
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
	request(t, s, "", "login", body{"username": "admin", "password": "local"}, 200)
}
