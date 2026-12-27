package identity

import (
	"context"
	"crypto/rand"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type OIDC struct {
	Issuer, ClientID, ClientSecret, Authorize, Token, Keys string
	Accounts                                               map[string]string
}

type oidcProvider struct {
	config   *OIDC
	client   *http.Client
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
}

func (c *OIDC) build(callback string, client *http.Client) (provider, error) {
	if !secureURL(c.Issuer) || !secureURL(c.Authorize) || !secureURL(c.Token) || !secureURL(c.Keys) || c.ClientID == "" || c.ClientSecret == "" || !validAccounts(c.Accounts) {
		return nil, invalid
	}
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), client), c.Keys)
	return &oidcProvider{
		config: c, client: client,
		oauth:    oauth2.Config{ClientID: c.ClientID, ClientSecret: c.ClientSecret, RedirectURL: callback, Scopes: []string{oidc.ScopeOpenID}, Endpoint: oauth2.Endpoint{AuthURL: c.Authorize, TokenURL: c.Token, AuthStyle: oauth2.AuthStyleInHeader}},
		verifier: oidc.NewVerifier(c.Issuer, keys, &oidc.Config{ClientID: c.ClientID}),
	}, nil
}

func (p *oidcProvider) start(state string, f *flow) (string, error) {
	f.verifier = oauth2.GenerateVerifier()
	f.nonce = rand.Text()
	return p.oauth.AuthCodeURL(state, oidc.Nonce(f.nonce), oauth2.S256ChallengeOption(f.verifier)), nil
}

func (p *oidcProvider) verify(r *http.Request, f flow) string {
	ctx, cancel := context.WithTimeout(oidc.ClientContext(r.Context(), p.client), 10*time.Second)
	defer cancel()
	q := r.URL.Query()
	if q.Get("code") == "" || (q.Has("iss") && q.Get("iss") != p.config.Issuer) {
		return ""
	}
	token, err := p.oauth.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(f.verifier))
	if err != nil {
		return ""
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := p.verifier.Verify(ctx, raw)
	if err != nil || id.Issuer != p.config.Issuer || id.Nonce != f.nonce || len(id.Audience) != 1 {
		return ""
	}
	var claims struct {
		Party string `json:"azp"`
	}
	if id.Claims(&claims) != nil || (claims.Party != "" && claims.Party != p.config.ClientID) {
		return ""
	}
	return p.config.Accounts[id.Subject]
}
