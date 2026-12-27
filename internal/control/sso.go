package control

import "net/http"

func (s *Server) sso(w http.ResponseWriter, r *http.Request, d *Document) {
	enabled := s.SSO != nil && s.selection(d).SSO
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
		username := s.SSO.Exchange(r)
		account, ok := d.Accounts[username]
		if username == "" || !ok || len(account.Roles) == 0 {
			reject(w, 401, "invalid sign-in")
			return
		}
		s.session(w, r, d, username, account.Roles)
		return
	}
	s.SSO.ServeHTTP(w, r)
}
