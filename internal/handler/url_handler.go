package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/go-redis/redis/v8"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"url-shortener/internal/service"
)

type URLHandler struct {
	Service *service.URLService
	Redis   *redis.Client
}

func (h *URLHandler) Shorten(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}

	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if body.URL == "" {
		http.Error(w, "URL is required", http.StatusBadRequest)
		return
	}

	// Validate URL format
	parsedURL, err := url.ParseRequestURI(body.URL)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		http.Error(w, "Invalid URL format", http.StatusBadRequest)
		return
	}

	urlObj, err := h.Service.CreateShortURL(context.Background(), body.URL)
	if err != nil {
		http.Error(w, "Failed to create short URL", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"short_url": "http://localhost:8080/" + urlObj.ShortCode,
	})
}

func (h *URLHandler) Redirect(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimPrefix(r.URL.Path, "/")
	ctx := context.Background()

	// 1 Check Redis
	cached, err := h.Redis.Get(ctx, code).Result()
	if err == nil {
		log.Printf("CACHE HIT: %s", code)

		http.Redirect(w, r, cached, http.StatusFound)
		return
	}
	fmt.Println("db hit, cache miss")
	//  Fetch from DB
	url, err := h.Service.GetOriginalURL(ctx, code)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// 3️⃣ Cache in Redis
	h.Redis.Set(ctx, code, url.OriginalURL, 10*time.Minute)

	http.Redirect(w, r, url.OriginalURL, http.StatusFound)
}
func (h *URLHandler) RateLimit(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)

		ctx := context.Background()

		key := "rate:" + ip
		count, _ := h.Redis.Incr(ctx, key).Result()

		if count == 1 {
			h.Redis.Expire(ctx, key, time.Minute)
		}

		if count > 10 {
			http.Error(w, "Too many requests", 429)
			return
		}

		next(w, r)
	}
}
