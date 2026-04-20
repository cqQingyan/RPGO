package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"rpbackend/internal/auth"
	"rpbackend/internal/config"
	"rpbackend/internal/httpapi"
	"rpbackend/internal/llm"
	"rpbackend/internal/service"
	"rpbackend/internal/store"
	"rpbackend/internal/store/memory"
	mongostore "rpbackend/internal/store/mongo"
)

func main() {
	cfg := config.Load()
	repository := pickRepository(cfg)
	authManager := pickAuthManager(cfg)
	provider := llm.NewProvider(cfg)
	appService := service.New(cfg, repository, provider)
	server := httpapi.New(cfg, authManager, appService)

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           withMiddleware(server.Handler(), cfg),
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       120 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("rp backend starting on %s", cfg.HTTPAddr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server failed: %v", err)
		}
	}()

	<-stop
	log.Println("shutdown signal received")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()
	server.Close()
	if closer, ok := repository.(interface{ Close(context.Context) error }); ok {
		if err := closer.Close(shutdownCtx); err != nil {
			log.Printf("repository close failed: %v", err)
		}
	}
	if err := authManager.Close(shutdownCtx); err != nil {
		log.Printf("auth manager close failed: %v", err)
	}
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

func pickRepository(cfg config.Config) store.Repository {
	if cfg.MongoURI != "" {
		ctx, cancel := context.WithTimeout(context.Background(), cfg.MongoTimeout)
		defer cancel()
		repo, err := mongostore.NewRepository(ctx, cfg.MongoURI, cfg.MongoDatabase)
		if err != nil {
			log.Printf("mongo init failed, falling back to in-memory repository: %v", err)
		} else {
			log.Printf("using mongo repository at %s/%s", cfg.MongoURI, cfg.MongoDatabase)
			return repo
		}
	}
	return memory.NewRepository()
}

func pickAuthManager(cfg config.Config) *auth.Manager {
	if cfg.MongoURI != "" {
		ctx, cancel := context.WithTimeout(context.Background(), cfg.MongoTimeout)
		defer cancel()
		store, err := auth.NewMongoStore(ctx, cfg.MongoURI, cfg.MongoDatabase)
		if err != nil {
			log.Printf("auth mongo init failed, falling back to in-memory auth: %v", err)
			return auth.NewManager(cfg.AuthSecret)
		}
		mgr, err := auth.NewManagerWithStore(cfg.AuthSecret, store)
		if err != nil {
			log.Printf("auth manager load failed, falling back to in-memory auth: %v", err)
			_ = store.Close(context.Background())
			return auth.NewManager(cfg.AuthSecret)
		}
		log.Printf("using mongo auth store at %s/%s", cfg.MongoURI, cfg.MongoDatabase)
		return mgr
	}
	return auth.NewManager(cfg.AuthSecret)
}

func withMiddleware(next http.Handler, cfg config.Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg.CORSAllowAll {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Session-Token, X-API-Token, X-API-Key")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
