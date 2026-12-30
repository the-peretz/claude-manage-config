package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"cmc/internal/control"
	"cmc/internal/identity"
	"cmc/internal/integrations"
	"cmc/internal/storage"
	"cmc/internal/telemetry"
)

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
func main() {
	dsn := env("CMC_DATABASE", "data/cmc.db")
	if !strings.HasPrefix(dsn, "postgres://") && !strings.HasPrefix(dsn, "postgresql://") {
		if err := os.MkdirAll(filepath.Dir(dsn), 0700); err != nil {
			log.Fatal("cannot create data directory")
		}
		protectDatabase(dsn)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := storage.Open(ctx, dsn)
	if err != nil {
		log.Fatal("cannot open or migrate database")
	}
	defer db.Close()
	api := &control.Server{Store: db, Workspace: env("CMC_WORKSPACE", "local"), Web: http.FileServer(http.Dir(env("CMC_WEB", "web/dist")))}
	api.Metrics, err = telemetry.New(context.Background(), os.Getenv("CMC_OTLP_METRICS_URL"))
	if err != nil {
		log.Fatal("invalid metrics endpoint")
	}
	if repo := os.Getenv("CMC_GITHUB_REPO"); repo != "" {
		api.Git = integrations.GitHub{Repo: repo, Branch: env("CMC_GITHUB_BRANCH", "main"), Reviewer: os.Getenv("CMC_GITHUB_REVIEWER_ID"), Token: os.Getenv("CMC_GITHUB_TOKEN")}
	}
	if loadProfiles(api, os.Getenv("CMC_INTEGRATIONS_FILE")) != nil {
		log.Fatal("cannot load integration profiles")
	}
	if path := os.Getenv("CMC_SIGNING_KEY"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			log.Fatal("cannot read signing key")
		}
		key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
		if err != nil || len(key) != ed25519.PrivateKeySize {
			log.Fatal("invalid signing key")
		}
		api.SigningKey = key
	}
	if path := os.Getenv("CMC_SSO_CONFIG"); path != "" {
		api.SSO, err = identity.Load(path, api.Workspace)
		if err != nil {
			log.Fatal("cannot load SSO configuration")
		}
	}
	if err := api.Bootstrap(ctx, env("CMC_USERNAME", "admin"), os.Getenv("CMC_PASSWORD")); err != nil {
		log.Fatal("workspace bootstrap failed, check database and initial CMC_PASSWORD (1–72 bytes)")
	}
	bindings := map[string]string{}
	for name, d := range api.Destinations {
		bindings[name] = d.Binding()
	}
	if len(bindings) > 0 && db.BindDestinations(ctx, api.Workspace, bindings) != nil {
		log.Fatal("cannot bind notification profiles, check unique destinations and labels and use new names for changed destinations")
	}
	cancel()
	run, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var workers sync.WaitGroup
	workers.Go(func() { api.RunRollouts(run) })
	workers.Go(func() { api.RunAlerts(run) })
	server := &http.Server{Handler: api, Addr: env("CMC_ADDR", "127.0.0.1:8080"), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("serving workspace at %s", server.Addr)
	workers.Go(func() {
		<-run.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if server.Shutdown(shutdown) != nil {
			_ = server.Close()
		}
	})
	err = server.ListenAndServe()
	stop()
	workers.Wait()
	if err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
