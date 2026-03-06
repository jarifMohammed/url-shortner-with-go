package repository

import (
	"context"
	"url-shortener/internal/model"

	"github.com/jackc/pgx/v5/pgxpool"
)

type URLRepository struct {
	DB *pgxpool.Pool
}

func (r *URLRepository) Save(ctx context.Context, url *model.URL) error {
	_, err := r.DB.Exec(ctx,
		"INSERT INTO urls (short_code, original_url) VALUES ($1, $2)",
		url.ShortCode, url.OriginalURL,
	)
	return err
}

func (r *URLRepository) FindByCode(ctx context.Context, code string) (*model.URL, error) {
	row := r.DB.QueryRow(ctx,
		"SELECT short_code, original_url FROM urls WHERE short_code=$1",
		code,
	)

	var url model.URL
	err := row.Scan(&url.ShortCode, &url.OriginalURL)
	if err != nil {
		return nil, err
	}

	return &url, nil
}
