package service

import (
	"context"
	"testing"

	"url-shortener/internal/model"

	"github.com/jackc/pgx/v5/pgconn"
)

type fakeStore struct {
	saveCalls int
	saveErrs  []error
	saved     []*model.URL
	findURL   *model.URL
	findErr   error
}

func (f *fakeStore) Save(ctx context.Context, url *model.URL) error {
	f.saveCalls++
	copied := *url
	f.saved = append(f.saved, &copied)

	if f.saveCalls <= len(f.saveErrs) {
		return f.saveErrs[f.saveCalls-1]
	}

	return nil
}

func (f *fakeStore) FindByCode(ctx context.Context, code string) (*model.URL, error) {
	return f.findURL, f.findErr
}

func TestCreateShortURLRetriesOnDuplicateKey(t *testing.T) {
	t.Parallel()

	repo := &fakeStore{
		saveErrs: []error{&pgconn.PgError{Code: "23505"}},
	}
	svc := &URLService{Repo: repo}

	got, err := svc.CreateShortURL(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("CreateShortURL returned error: %v", err)
	}

	if repo.saveCalls != 2 {
		t.Fatalf("expected 2 save attempts, got %d", repo.saveCalls)
	}

	if got == nil {
		t.Fatal("expected URL result, got nil")
	}

	if got.OriginalURL != "https://example.com" {
		t.Fatalf("expected original URL to be preserved, got %q", got.OriginalURL)
	}

	if got.ShortCode == "" {
		t.Fatal("expected generated short code to be set")
	}
}

func TestGetOriginalURLDelegatesToStore(t *testing.T) {
	t.Parallel()

	want := &model.URL{ShortCode: "abc123", OriginalURL: "https://example.com"}
	repo := &fakeStore{findURL: want}
	svc := &URLService{Repo: repo}

	got, err := svc.GetOriginalURL(context.Background(), "abc123")
	if err != nil {
		t.Fatalf("GetOriginalURL returned error: %v", err)
	}

	if got != want {
		t.Fatalf("expected %v, got %v", want, got)
	}
}
