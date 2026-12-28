package service

import (
	"context"
	"errors"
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

func TestCreateShortURLFailsAfterMaxDuplicateRetries(t *testing.T) {
	t.Parallel()

	dup := &pgconn.PgError{Code: "23505"}
	repo := &fakeStore{saveErrs: []error{dup, dup, dup, dup, dup}}
	svc := &URLService{Repo: repo}

	if _, err := svc.CreateShortURL(context.Background(), "https://example.com"); err == nil {
		t.Fatal("expected error after exhausting retries, got nil")
	}
	if repo.saveCalls != 5 {
		t.Fatalf("expected 5 save attempts, got %d", repo.saveCalls)
	}
}

func TestCreateShortURLDoesNotRetryOnNonUniqueError(t *testing.T) {
	t.Parallel()

	dbErr := errors.New("connection refused")
	repo := &fakeStore{saveErrs: []error{dbErr}}
	svc := &URLService{Repo: repo}

	_, err := svc.CreateShortURL(context.Background(), "https://example.com")
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected %v, got %v", dbErr, err)
	}
	if repo.saveCalls != 1 {
		t.Fatalf("expected 1 save attempt, got %d", repo.saveCalls)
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

func TestGetOriginalURLPropagatesError(t *testing.T) {
	t.Parallel()

	notFound := errors.New("no rows")
	repo := &fakeStore{findErr: notFound}
	svc := &URLService{Repo: repo}

	if _, err := svc.GetOriginalURL(context.Background(), "missing"); !errors.Is(err, notFound) {
		t.Fatalf("expected %v, got %v", notFound, err)
	}
}
