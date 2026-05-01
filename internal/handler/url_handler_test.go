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

	"url-shortener/internal/model"
)

type fakeURLService struct {
	createOriginal string
	createURL      *model.URL
	createErr      error
}

func (f *fakeURLService) CreateShortURL(ctx context.Context, original string) (*model.URL, error) {
	f.createOriginal = original
	return f.createURL, f.createErr
}

func (f *fakeURLService) GetOriginalURL(ctx context.Context, code string) (*model.URL, error) {
	return nil, errors.New("not implemented")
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

func TestShortenRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	h := &URLHandler{Service: &fakeURLService{createURL: &model.URL{ShortCode: "abc123"}}}
	req := httptest.NewRequest(http.MethodPost, "http://internal.local/shorten", strings.NewReader(`{`))
	rec := httptest.NewRecorder()

	h.Shorten(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
}
