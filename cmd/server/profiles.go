package main

import (
	"cmc/internal/control"
	"cmc/internal/integrations"
	"cmc/internal/telemetry"
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
)

func loadProfiles(api *control.Server, path string) error {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var profiles struct {
		GitHub  map[string]struct{ Repo, Branch, Reviewer, TokenEnv string }
		Metrics map[string]string
	}
	if err = json.Unmarshal(raw, &profiles); err != nil {
		return err
	}
	valid := regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$")
	bad := errors.New("invalid profile")
	api.GitProfiles = make(map[string]control.GitVerifier)
	for name, g := range profiles.GitHub {
		if !valid.MatchString(name) || name == "default" || g.TokenEnv == "" {
			return bad
		}
		verifier := integrations.GitHub{Repo: g.Repo, Branch: g.Branch, Reviewer: g.Reviewer, Token: os.Getenv(g.TokenEnv)}
		if !verifier.Configured(api.Workspace) {
			return bad
		}
		api.GitProfiles[name] = verifier
	}
	api.MetricProfiles = make(map[string]*telemetry.Exporter)
	for name, url := range profiles.Metrics {
		if !valid.MatchString(name) || name == "default" || url == "" {
			return bad
		}
		exporter, err := telemetry.New(context.Background(), url)
		if err != nil {
			return bad
		}
		api.MetricProfiles[name] = exporter
	}
	return nil
}
