package identity

import (
	"crypto/x509"
	"encoding/base64"
	"net/http"
	"net/url"

	"github.com/crewjam/saml"
	"github.com/crewjam/saml/samlsp"
)

type SAML struct {
	Issuer, EntityID, SSO, Certificate string
	Accounts                           map[string]string
}

type samlProvider struct {
	config *SAML
	sp     *saml.ServiceProvider
}

func (c *SAML) build(callback string) (provider, error) {
	if c.Issuer == "" || c.EntityID == "" || !secureURL(c.SSO) || !validAccounts(c.Accounts) {
		return nil, invalid
	}
	der, err := base64.StdEncoding.DecodeString(c.Certificate)
	if err != nil {
		return nil, invalid
	}
	if _, err := x509.ParseCertificate(der); err != nil {
		return nil, invalid
	}
	acs, err := url.Parse(callback)
	if err != nil {
		return nil, invalid
	}
	return &samlProvider{config: c, sp: &saml.ServiceProvider{
		AcsURL: *acs, EntityID: c.EntityID,
		IDPMetadata: &saml.EntityDescriptor{EntityID: c.Issuer}, IDPCertificate: &c.Certificate,
		AuthnNameIDFormat:    saml.PersistentNameIDFormat,
		RejectSHA1Signatures: true, RejectUnknownConditions: true, ReplayCache: samlsp.NewMemoryReplayCache(4096),
	}}, nil
}

func (p *samlProvider) start(state string, f *flow) (string, error) {
	req, err := p.sp.MakeAuthenticationRequest(p.config.SSO, saml.HTTPRedirectBinding, saml.HTTPPostBinding)
	if err != nil {
		return "", err
	}
	f.nonce = req.ID
	redirect, err := req.Redirect(state, p.sp)
	if err != nil {
		return "", err
	}
	return redirect.String(), nil
}

func (p *samlProvider) verify(r *http.Request, f flow) string {
	raw, err := base64.StdEncoding.DecodeString(r.PostForm.Get("SAMLResponse"))
	if err != nil {
		return ""
	}
	a, err := p.sp.ParseXMLResponse(raw, []string{f.nonce}, p.sp.AcsURL)
	if err != nil || a.Subject == nil || a.Subject.NameID == nil || len(a.AuthnStatements) == 0 {
		return ""
	}
	id := a.Subject.NameID
	if id.Format != string(saml.PersistentNameIDFormat) || (id.NameQualifier != "" && id.NameQualifier != p.config.Issuer) || (id.SPNameQualifier != "" && id.SPNameQualifier != p.config.EntityID) {
		return ""
	}
	return p.config.Accounts[id.Value]
}
