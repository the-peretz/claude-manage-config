package control

import "net/http"

func (s *Server) sso(w http.ResponseWriter, r *http.Request) {
	x, err := s.currentAccess(r.Context())
	if err != nil {
		reject(w, 500, "cannot load workspace")
		return
	}
	enabled := s.SSO != nil && x.sso
	if r.Method == "GET" && r.URL.Path == "/api/sso/providers" {
		providers := []string{}
		if enabled {
			providers = s.SSO.Providers()
		}
		respond(w, 200, map[string][]string{"providers": providers})
		return
	}
	if !enabled {
		reject(w, 404, "SSO disabled")
		return
	}
	if r.URL.Path == "/api/sso/exchange" {
		// The ticket is single use, so consume it once, outside any retry.
		username := s.SSO.Exchange(r)
		if username == "" {
			reject(w, 401, "invalid sign-in")
			return
		}
		s.apply(w, r, func() {}, func(w http.ResponseWriter, d *Document) {
			if !s.selection(d).SSO {
				reject(w, 404, "SSO disabled")
				return
			}
			account, ok := d.Accounts[username]
			if !ok || len(account.Roles) == 0 {
				reject(w, 401, "invalid sign-in")
				return
			}
			s.session(w, r, d, username, account.Roles)
		})
		return
	}
	s.SSO.ServeHTTP(w, r)
}
