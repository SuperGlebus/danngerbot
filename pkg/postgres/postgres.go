package postgres

import (
	"DangerBot/internal/config"
	"context"
	"fmt"
	"github.com/go-faster/errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

func NewPgxConn(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, error) {
	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s",
		cfg.DB.User,
		cfg.DB.Password,
		cfg.DB.Host,
		cfg.DB.Port,
		cfg.DB.Name,
	)

	var err error
	maxRetries := 10
	retryDelay := time.Second

	for i := 0; i < maxRetries; i++ {
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			return nil, err
		}
		if err == nil {
			return pool, nil // подключение успешно
		}
		err = pool.Ping(ctx)
		if err != nil {
			pool.Close()
			return nil, err
		}
		fmt.Printf("pgx connect error (attempt %d/%d): %v\n", i+1, maxRetries, err)

		// Ждем перед следующей попыткой
		select {
		case <-time.After(retryDelay):
			// Можно применить экспоненциальный бэк-офф, увеличивая задержку
			retryDelay *= 2
		case <-ctx.Done():
			// Контекст отменен, прекращаем попытки
			return nil, ctx.Err()
		}
	}

	return nil, fmt.Errorf("pgx failed to connect after %d attempts: %w", maxRetries, err)
}
func RunMigrations(cfg *config.Config) error {
	m, err := migrate.New(
		"file://database/migrations",
		fmt.Sprintf(
			"postgres://%s:%s@%s:%s/%s?sslmode=disable",
			cfg.DB.User,
			cfg.DB.Password,
			cfg.DB.Host,
			cfg.DB.Port,
			cfg.DB.Name,
		),
	)
	if err != nil {
		return err
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	log.Println("Migrations applied successfully")
	return nil
}
