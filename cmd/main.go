package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"url-shortener/internal/handler"
	"url-shortener/internal/repository"
	"url-shortener/internal/service"

	"github.com/go-redis/redis/v8"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:         addr,
		Handler:      h,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	ctx := context.Background()
	dbURL := getenv("DATABASE_URL", "postgres://postgres:pass@localhost:5432/shortener")
	redisAddr := getenv("REDIS_ADDR", "localhost:6379")
	serverAddr := getenv("SERVER_ADDR", ":8080")
	trustProxy := strings.EqualFold(os.Getenv("TRUST_PROXY"), "true")

	// Database connection
	dbpool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer dbpool.Close()

	// Redis connection
	rdb := redis.NewClient(&redis.Options{
		Addr: redisAddr,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatal(err)
	}
	defer rdb.Close()

	// Dependency injection
	repo := &repository.URLRepository{DB: dbpool}
	svc := &service.URLService{Repo: repo}
	h := &handler.URLHandler{
		Service:    svc,
		Redis:      rdb,
		TrustProxy: trustProxy,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/shorten", h.RateLimit(h.Shorten))
	mux.HandleFunc("/", h.RateLimit(h.Redirect))

	server := newHTTPServer(serverAddr, mux)

	// Run server in goroutine
	go func() {
		log.Printf("Server running on %s", serverAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Listen error: %v", err)
		}
	}()

	// Wait for interrupt signal (Ctrl+C)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")

	// Create context with timeout
	ctxShutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(ctxShutdown); err != nil {
		log.Printf("Server shutdown failed: %v", err)
	}

	log.Println("Server exited properly")
}

func getenv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
