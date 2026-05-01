package service

import (
	"context"
	"errors"
	"fmt"
	"url-shortener/internal/model"
	"url-shortener/pkg/base62"

	"github.com/jackc/pgx/v5/pgconn"
)

type URLService struct {
	Repo URLStore
}

type URLStore interface {
	Save(ctx context.Context, url *model.URL) error
	FindByCode(ctx context.Context, code string) (*model.URL, error)
}

func (s *URLService) CreateShortURL(ctx context.Context, original string) (*model.URL, error) {
	var urlObj *model.URL
	var err error

	for i := 0; i < 5; i++ { // retry up to 5 times
		code := base62.Generate(6)

		urlObj = &model.URL{
			ShortCode:   code,
			OriginalURL: original,
		}

		err = s.Repo.Save(ctx, urlObj)
		if err == nil {
			return urlObj, nil
		}

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
			return nil, err
		}
	}

	return nil, fmt.Errorf("failed to generate unique short code")

}

func (s *URLService) GetOriginalURL(ctx context.Context, code string) (*model.URL, error) {
	return s.Repo.FindByCode(ctx, code)
}
