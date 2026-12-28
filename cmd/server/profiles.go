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
		GitHub            map[string]struct{ Repo, Branch, Reviewer, TokenEnv string }
		Metrics           map[string]string
		NotificationLabel string
		Notifications     map[string]struct{ Type, URLEnv, TokenEnv string }
	}
	if err = json.Unmarshal(raw, &profiles); err != nil {
		return err
	}
	valid := regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$")
	bad := errors.New("invalid profile")
	if profiles.NotificationLabel != "" && !regexp.MustCompile("^[a-z0-9-]{1,48}$").MatchString(profiles.NotificationLabel) {
		return bad
	}
	api.NotificationLabel = profiles.NotificationLabel
	api.Destinations = make(map[string]*integrations.Destination)
	for name, cfg := range profiles.Notifications {
		if !valid.MatchString(name) || name == "default" || cfg.URLEnv == "" {
			return bad
		}
		var token string
		if cfg.TokenEnv != "" {
			token = os.Getenv(cfg.TokenEnv)
			if cfg.Type != "webhook" || token == "" {
				return bad
			}
		}
		target, e := integrations.NewDestination(cfg.Type, profiles.NotificationLabel, os.Getenv(cfg.URLEnv), token)
		if e != nil {
			return bad
		}
		api.Destinations[name] = target
	}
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
