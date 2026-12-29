package handler

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"url-shortener/internal/model"
)

type fakeURLService struct {
	createOriginal string
	createURL      *model.URL
	createErr      error

	getCode  string
	getCalls int
	getURL   *model.URL
	getErr   error
}

func (f *fakeURLService) CreateShortURL(_ context.Context, original string) (*model.URL, error) {
	f.createOriginal = original
	return f.createURL, f.createErr
}

func (f *fakeURLService) GetOriginalURL(_ context.Context, code string) (*model.URL, error) {
	f.getCalls++
	f.getCode = code
	return f.getURL, f.getErr
}

type fakeCache struct {
	values     map[string]string
	getErr     error
	setCalled  bool
	setKey     string
	setVal     string
	setTTL     time.Duration
	incrResult int64
	incrErr    error
	lastKey    string
	lastWindow int
	incrCalls  int
}

func (c *fakeCache) Get(_ context.Context, key string) (string, error) {
	if c.getErr != nil {
		return "", c.getErr
	}
	v, ok := c.values[key]
	if !ok {
		return "", errors.New("cache miss")
	}
	return v, nil
}

func (c *fakeCache) Set(_ context.Context, key string, value string, ttl time.Duration) error {
	c.setCalled = true
	c.setKey = key
	c.setVal = value
	c.setTTL = ttl
	return nil
}

func (c *fakeCache) IncrWithExpiry(_ context.Context, key string, windowSeconds int) (int64, error) {
	c.incrCalls++
	c.lastKey = key
	c.lastWindow = windowSeconds
	if c.incrErr != nil {
		return 0, c.incrErr
	}
	return c.incrResult, nil
}

func TestShortenReturnsHostBasedURL(t *testing.T) {
	t.Parallel()

	service := &fakeURLService{createURL: &model.URL{ShortCode: "abc123"}}
	h := &URLHandler{Service: service}

	req := httptest.NewRequest(http.MethodPost, "http://internal.local/shorten", strings.NewReader(`{"url":"https://example.com/path"}`))
	req.Host = "api.example.com"
	req.TLS = &tls.ConnectionState{}
	rec := httptest.NewRecorder()

	h.Shorten(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if payload["short_url"] != "https://api.example.com/abc123" {
		t.Fatalf("unexpected short_url: %q", payload["short_url"])
	}

	if service.createOriginal != "https://example.com/path" {
		t.Fatalf("expected original URL to be forwarded, got %q", service.createOriginal)
	}
}

func TestShortenValidationAndErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		method string
		body   string
		svcErr error
		want   int
	}{
		{name: "rejects non-POST method", method: http.MethodGet, body: ``, want: http.StatusMethodNotAllowed},
		{name: "rejects invalid JSON", method: http.MethodPost, body: `{`, want: http.StatusBadRequest},
		{name: "rejects empty URL", method: http.MethodPost, body: `{"url":""}`, want: http.StatusBadRequest},
		{name: "rejects javascript scheme", method: http.MethodPost, body: `{"url":"javascript://alert(1)"}`, want: http.StatusBadRequest},
		{name: "rejects relative URL", method: http.MethodPost, body: `{"url":"/only-path"}`, want: http.StatusBadRequest},
		{name: "returns 500 on service error", method: http.MethodPost, body: `{"url":"https://example.com"}`, svcErr: errors.New("db down"), want: http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := &URLHandler{Service: &fakeURLService{createURL: &model.URL{ShortCode: "abc123"}, createErr: tc.svcErr}}
			req := httptest.NewRequest(tc.method, "http://internal.local/shorten", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			h.Shorten(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("expected status %d, got %d", tc.want, rec.Code)
			}
		})
	}
}

func TestRedirect(t *testing.T) {
	t.Parallel()

	t.Run("serves cache hit without querying service", func(t *testing.T) {
		t.Parallel()
		svc := &fakeURLService{}
		cache := &fakeCache{values: map[string]string{"hit123": "https://cached.example.com"}}
		h := &URLHandler{Service: svc, Cache: cache}

		req := httptest.NewRequest(http.MethodGet, "/hit123", nil)
		rec := httptest.NewRecorder()

		h.Redirect(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("expected 302, got %d", rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "https://cached.example.com" {
			t.Fatalf("unexpected redirect location: %q", loc)
		}
		if svc.getCalls != 0 {
			t.Fatalf("expected service not to be called on cache hit, got %d", svc.getCalls)
		}
	})

	t.Run("queries service and populates cache on miss", func(t *testing.T) {
		t.Parallel()
		svc := &fakeURLService{getURL: &model.URL{ShortCode: "miss1", OriginalURL: "https://origin.example.com"}}
		cache := &fakeCache{values: map[string]string{}}
		h := &URLHandler{Service: svc, Cache: cache}

		req := httptest.NewRequest(http.MethodGet, "/miss1", nil)
		rec := httptest.NewRecorder()

		h.Redirect(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("expected 302, got %d", rec.Code)
		}
		if !cache.setCalled || cache.setKey != "miss1" || cache.setVal != "https://origin.example.com" || cache.setTTL != 10*time.Minute {
			t.Fatalf("unexpected cache write: called=%v key=%q val=%q ttl=%v", cache.setCalled, cache.setKey, cache.setVal, cache.setTTL)
		}
	})

	t.Run("returns 404 when code does not exist", func(t *testing.T) {
		t.Parallel()
		svc := &fakeURLService{getErr: errors.New("not found")}
		cache := &fakeCache{values: map[string]string{}}
		h := &URLHandler{Service: svc, Cache: cache}

		req := httptest.NewRequest(http.MethodGet, "/missing", nil)
		rec := httptest.NewRecorder()

		h.Redirect(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

func TestRateLimit(t *testing.T) {
	t.Parallel()

	t.Run("uses atomic increment-with-expiry and allows requests within limit", func(t *testing.T) {
		t.Parallel()
		cache := &fakeCache{incrResult: 1}
		h := &URLHandler{Cache: cache}

		called := false
		handler := h.RateLimit(func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/abc", nil)
		req.RemoteAddr = "203.0.113.10:54321"
		req.Header.Set("X-Forwarded-For", "198.51.100.7") // must be ignored when TrustProxy is false
		rec := httptest.NewRecorder()

		handler(rec, req)

		if !called || rec.Code != http.StatusOK {
			t.Fatalf("expected request to proceed, called=%v code=%d", called, rec.Code)
		}
		if cache.incrCalls != 1 || cache.lastKey != "rate:203.0.113.10" || cache.lastWindow != 60 {
			t.Fatalf("unexpected atomic rate limit call: calls=%d key=%q window=%d", cache.incrCalls, cache.lastKey, cache.lastWindow)
		}
	})

	t.Run("reads leftmost X-Forwarded-For IP when TrustProxy is enabled", func(t *testing.T) {
		t.Parallel()
		cache := &fakeCache{incrResult: 2}
		h := &URLHandler{Cache: cache, TrustProxy: true}

		handler := h.RateLimit(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/abc", nil)
		req.RemoteAddr = "10.0.0.1:4444"
		req.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.1")
		rec := httptest.NewRecorder()

		handler(rec, req)

		if cache.lastKey != "rate:198.51.100.7" {
			t.Fatalf("expected client IP from X-Forwarded-For, got %q", cache.lastKey)
		}
	})

	t.Run("returns 429 when request count exceeds limit", func(t *testing.T) {
		t.Parallel()
		cache := &fakeCache{incrResult: 11}
		h := &URLHandler{Cache: cache}

		called := false
		handler := h.RateLimit(func(w http.ResponseWriter, _ *http.Request) {
			called = true
		})

		req := httptest.NewRequest(http.MethodGet, "/abc", nil)
		req.RemoteAddr = "203.0.113.10"
		rec := httptest.NewRecorder()

		handler(rec, req)

		if called || rec.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429 without calling next, called=%v code=%d", called, rec.Code)
		}
	})

	t.Run("returns 503 when rate limit backend is unavailable", func(t *testing.T) {
		t.Parallel()
		cache := &fakeCache{incrErr: errors.New("redis down")}
		h := &URLHandler{Cache: cache}

		handler := h.RateLimit(func(w http.ResponseWriter, _ *http.Request) {
			t.Fatal("next handler must not run on backend failure")
		})

		req := httptest.NewRequest(http.MethodGet, "/abc", nil)
		req.RemoteAddr = "203.0.113.10:1234"
		rec := httptest.NewRecorder()

		handler(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
	})
}
