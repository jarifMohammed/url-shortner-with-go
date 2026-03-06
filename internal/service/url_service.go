package service

import (
	"context"
	"fmt"
	"strings"
	"url-shortener/internal/model"
	"url-shortener/internal/repository"
	"url-shortener/pkg/base62"
)

type URLService struct {
	Repo *repository.URLRepository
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

		// retry only if unique constraint violation
		if !strings.Contains(err.Error(), "duplicate") {
			return nil, err
		}
	}

	return nil, fmt.Errorf("failed to generate unique short code")

}

func (s *URLService) GetOriginalURL(ctx context.Context, code string) (*model.URL, error) {
	return s.Repo.FindByCode(ctx, code)
}
