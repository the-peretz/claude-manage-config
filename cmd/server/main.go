package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cmc/internal/control"
	"cmc/internal/storage"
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
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := storage.Open(ctx, dsn)
	if err != nil {
		log.Fatal("cannot open or migrate database")
	}
	defer db.Close()
	api := &control.Server{Store: db, Workspace: env("CMC_WORKSPACE", "local"), Web: http.FileServer(http.Dir(env("CMC_WEB", "web/dist")))}
	if err := api.Bootstrap(ctx, env("CMC_USERNAME", "admin"), os.Getenv("CMC_PASSWORD")); err != nil {
		log.Fatal("workspace bootstrap failed, check database and initial CMC_PASSWORD (1–72 bytes)")
	}
	cancel()
	server := &http.Server{Handler: api, Addr: env("CMC_ADDR", "127.0.0.1:8080"), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("serving workspace at %s", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
