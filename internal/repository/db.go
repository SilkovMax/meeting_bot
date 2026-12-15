package repository

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DB database connection pool
type DB struct {
	Pool *pgxpool.Pool
}

// NewDB connects to postgres
func NewDB(ctx context.Context, dsn string) (*DB, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	slog.Info("db connected")
	return &DB{Pool: pool}, nil
}

// Close closes db connection
func (d *DB) Close() {
	d.Pool.Close()
}
