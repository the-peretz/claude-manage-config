# Single sign-on

Leave `CMC_SSO_CONFIG` unset for local sign-in only. To add OIDC, SAML or both, point it at a private JSON file readable by the server. Keep the file outside the repository and the web root. Mount it read-only in containers. Local sign-in stays available.

1. Serve the dashboard and API at one HTTPS origin. If terminating TLS at a proxy, preserve the public Host header, restrict direct access to the server and exclude callback queries, request bodies and cookies from logs.
2. As a workspace owner, provision accounts through `POST /api/accounts` with explicit roles. Use a unique random local password per account. Keep a separate local recovery account.
3. Copy the provider settings from your trusted IdP configuration. Replace the example values below and remove unused provider sections. Set `workspace` to the server's `CMC_WORKSPACE` (default `local`). The origin has no path or trailing slash. Use HTTPS endpoint URLs without query strings or fragments.
4. Restart the server. Test both sign-in and access restrictions with a low-privilege account before enabling administrative mappings.

```json
{
  "workspace": "local",
  "origin": "https://console.example",
  "oidc": {
    "issuer": "https://idp.example",
    "clientID": "console",
    "clientSecret": "REPLACE_WITH_PRIVATE_CLIENT_SECRET",
    "authorize": "https://idp.example/authorize",
    "token": "https://idp.example/token",
    "keys": "https://idp.example/jwks",
    "accounts": { "stable-subject-001": "reviewer" }
  },
  "saml": {
    "issuer": "https://idp.example/entity",
    "entityID": "urn:console",
    "sso": "https://idp.example/login",
    "certificate": "REPLACE_WITH_BASE64_DER_SIGNING_CERTIFICATE",
    "accounts": { "persistent-id-001": "reviewer" }
  }
}
```

## Provider settings

- **OIDC** uses authorization code flow with PKCE S256, client secret basic authentication and the `openid` scope. Register `https://console.example/api/sso/oidc` as the exact redirect URI and use query response mode. Configure RS256 ID tokens with the client ID as the sole audience. Map the issuer's exact `sub` value to a local username. The server uses the configured endpoints directly. Its HTTP client times out after eight seconds and refuses redirects.
- **SAML** uses SP-initiated sign-in with an unsigned HTTP-Redirect request and a signed, unencrypted HTTP-POST response or signed assertion. Set the audience to `entityID` and the assertion consumer service to `https://console.example/api/sso/saml`. Set `issuer` to the IdP entity ID. Supply the IdP signing certificate as a single base64 DER string without PEM headers. Configure persistent NameIDs, map their exact values and rotate the pinned certificate before expiry. Unsolicited sign-in is disabled.

## Sessions and operations

The dashboard lists configured providers through `GET /api/sso/providers`. Starting sign-in sets a secure HTTP-only browser cookie and creates a single-use request valid for five minutes. SAML requires the browser to return this cookie on a cross-site POST. On success the server sets a separate one-minute single-use HTTP-only cookie and redirects to `/#sso`. The dashboard exchanges it via a same-origin JSON POST to `/api/sso/exchange`. The server loads the mapped account's roles from this workspace and issues its usual twelve-hour session. Provider role and email claims grant no privileges.

Pending requests, exchange tickets and the SAML replay cache are process-local. Use one server or ensure all steps of each login reach the same instance. Start sign-in again after a restart. Removing a mapping prevents new sign-ins through it after restart. Revoke existing credentials separately through `/api/revoke` and manage local password access independently. Dashboard logout ends the application session only.

The automated tests use a synthetic HTTPS token service and locally signed SAML responses. A disposable Keycloak OIDC test also exercised sign-in, viewer authorization and logout in Chrome. Verify your provider configuration, browser cookie policies, proxy behavior and certificate rotation in your own deployment.
