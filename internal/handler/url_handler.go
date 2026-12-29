package handler

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"url-shortener/internal/model"

	"github.com/go-redis/redis/v8"
)

const rateLimitWindowSeconds = 60

// Atomic fixed-window counter: prevents permanent IP lockout if the process
// crashes between INCR and EXPIRE.
const rateLimitLua = `
local count = redis.call("INCR", KEYS[1])
if count == 1 then
  redis.call("EXPIRE", KEYS[1], ARGV[1])
end
return count
`

// CacheClient abstracts Redis operations used by URLHandler for unit testing.
type CacheClient interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value string, ttl time.Duration) error
	IncrWithExpiry(ctx context.Context, key string, windowSeconds int) (int64, error)
}

type redisCache struct {
	client *redis.Client
}

func (c redisCache) Get(ctx context.Context, key string) (string, error) {
	return c.client.Get(ctx, key).Result()
}

func (c redisCache) Set(ctx context.Context, key string, value string, ttl time.Duration) error {
	return c.client.Set(ctx, key, value, ttl).Err()
}

func (c redisCache) IncrWithExpiry(ctx context.Context, key string, windowSeconds int) (int64, error) {
	return c.client.Eval(ctx, rateLimitLua, []string{key}, windowSeconds).Int64()
}

type URLHandler struct {
	Service    URLService
	Redis      *redis.Client
	Cache      CacheClient
	TrustProxy bool
}

func (h *URLHandler) cache() CacheClient {
	if h.Cache != nil {
		return h.Cache
	}
	if h.Redis != nil {
		return redisCache{client: h.Redis}
	}
	return nil
}

type URLService interface {
	CreateShortURL(ctx context.Context, original string) (*model.URL, error)
	GetOriginalURL(ctx context.Context, code string) (*model.URL, error)
}

func (h *URLHandler) Shorten(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var body struct {
		URL string `json:"url"`
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if body.URL == "" {
		http.Error(w, "URL is required", http.StatusBadRequest)
		return
	}

	parsedURL, err := url.ParseRequestURI(body.URL)
	if err != nil || parsedURL.Host == "" || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		http.Error(w, "Invalid URL format", http.StatusBadRequest)
		return
	}

	urlObj, err := h.Service.CreateShortURL(r.Context(), body.URL)
	if err != nil {
		http.Error(w, "Failed to create short URL", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	baseURL := requestBaseURL(r)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"short_url": baseURL + "/" + urlObj.ShortCode,
	})
}

func (h *URLHandler) Redirect(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimPrefix(r.URL.Path, "/")
	ctx := r.Context()
	cache := h.cache()

	if cache != nil {
		cached, err := cache.Get(ctx, code)
		if err == nil {
			log.Printf("CACHE HIT: %s", code)
			http.Redirect(w, r, cached, http.StatusFound)
			return
		}
	}

	log.Printf("cache miss: %s", code)
	urlObj, err := h.Service.GetOriginalURL(ctx, code)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if cache != nil {
		if err := cache.Set(ctx, code, urlObj.OriginalURL, 10*time.Minute); err != nil {
			log.Printf("cache write failed for %s: %v", code, err)
		}
	}

	http.Redirect(w, r, urlObj.OriginalURL, http.StatusFound)
}

func (h *URLHandler) clientIP(r *http.Request) string {
	if h.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if first, _, _ := strings.Cut(xff, ","); strings.TrimSpace(first) != "" {
				return strings.TrimSpace(first)
			}
		}
	}

	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

func (h *URLHandler) RateLimit(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := h.clientIP(r)
		ctx := r.Context()
		cache := h.cache()

		key := "rate:" + ip
		count, err := cache.IncrWithExpiry(ctx, key, rateLimitWindowSeconds)
		if err != nil {
			log.Printf("rate limit counter failed for %s: %v", ip, err)
			http.Error(w, "rate limit unavailable", http.StatusServiceUnavailable)
			return
		}

		if count > 10 {
			http.Error(w, "Too many requests", http.StatusTooManyRequests)
			return
		}

		next(w, r)
	}
}

func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}

	return scheme + "://" + r.Host
}
