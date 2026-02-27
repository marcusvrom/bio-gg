package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"

	"github.com/marcusvrom/bio-gg/internal/config"
	"github.com/marcusvrom/bio-gg/internal/handlers"
	"github.com/marcusvrom/bio-gg/internal/repository"
)

func main() {
	// Load .env if it exists — silently ignored in production where env vars
	// come from IAM / ECS task definitions, not a file.
	_ = godotenv.Load()

	cfg := config.Load()

	db, err := repository.NewDynamoClient(cfg)
	if err != nil {
		log.Fatalf("dynamodb init: %v", err)
	}

	r := chi.NewRouter()

	// ── Global middleware ──────────────────────────────────────────────────────
	r.Use(middleware.RequestID)  // injects X-Request-Id header
	r.Use(middleware.RealIP)     // reads X-Forwarded-For / X-Real-IP
	r.Use(middleware.Logger)     // structured request logging
	r.Use(middleware.Recoverer)  // recover from panics, return 500

	// ── Routes ────────────────────────────────────────────────────────────────
	r.Get("/health", handlers.Health(db))

	// Discord OAuth2 — gate to all authenticated features.
	r.Get("/auth/discord", handlers.DiscordLogin(cfg))
	r.Get("/auth/discord/callback", handlers.DiscordCallback(cfg, db))
	r.Post("/auth/logout", handlers.Logout())

	// Public profile page — single DynamoDB Query returns everything.
	r.Get("/u/{username}", handlers.GetProfile(db))

	// ── Server ────────────────────────────────────────────────────────────────
	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start in a goroutine so we can listen for the shutdown signal below.
	go func() {
		log.Printf("bio.gg API listening on :%s (env=%s)", cfg.Port, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	// ── Graceful shutdown ──────────────────────────────────────────────────────
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutdown signal received — draining connections...")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("graceful shutdown failed: %v", err)
	}

	log.Println("server stopped cleanly")
}
