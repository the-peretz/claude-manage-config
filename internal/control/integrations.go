package control

import (
	"slices"

	"cmc/internal/telemetry"
)

// Only profile names are persisted or returned to workspace owners.
type Selection struct {
	Git     string `json:"git"`
	Metrics string `json:"metrics"`
	SSO     bool   `json:"sso"`
}
type integrationView struct {
	Selected  Selection `json:"selected"`
	Git       []string  `json:"git"`
	Metrics   []string  `json:"metrics"`
	Providers []string  `json:"providers"`
}

func (s *Server) selection(d *Document) Selection {
	if d.Selected != nil {
		return *d.Selected
	}
	cfg := Selection{SSO: s.SSO != nil}
	if s.Git != nil {
		cfg.Git = "default"
	}
	if s.Metrics != nil {
		cfg.Metrics = "default"
	}
	return cfg
}

func (s *Server) verifier(name string) GitVerifier {
	if name == "default" {
		return s.Git
	}
	return s.GitProfiles[name]
}
func (s *Server) exporter(name string) *telemetry.Exporter {
	if name == "default" {
		return s.Metrics
	}
	return s.MetricProfiles[name]
}
func (s *Server) options(d *Document) *integrationView {
	v := &integrationView{Selected: s.selection(d), Git: []string{}, Metrics: []string{}, Providers: s.SSO.Providers()}
	if s.Git != nil {
		v.Git = append(v.Git, "default")
	}
	if s.Metrics != nil {
		v.Metrics = append(v.Metrics, "default")
	}
	for k := range s.GitProfiles {
		v.Git = append(v.Git, k)
	}
	for k := range s.MetricProfiles {
		v.Metrics = append(v.Metrics, k)
	}
	slices.Sort(v.Git)
	slices.Sort(v.Metrics)
	return v
}
