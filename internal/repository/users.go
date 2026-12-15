package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"meeting-bot/internal/model"
)

// GetOrCreateUser return user or create new
func (d *DB) GetOrCreateUser(ctx context.Context, tgUserID int64) (model.User, error) {
	var u model.User

	err := d.Pool.QueryRow(ctx, `
		INSERT INTO users (tg_user_id) VALUES ($1)
		ON CONFLICT (tg_user_id) DO NOTHING
		RETURNING id, tg_user_id, created_at`, tgUserID).
		Scan(&u.ID, &u.TgUserID, &u.CreatedAt)
	if err == nil {
		return u, nil // new user create
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, err
	}

	// user exists, read it
	err = d.Pool.QueryRow(ctx, `
		SELECT id, tg_user_id, created_at
		FROM users WHERE tg_user_id = $1`, tgUserID).
		Scan(&u.ID, &u.TgUserID, &u.CreatedAt)
	if err != nil {
		return model.User{}, err
	}
	return u, nil
}
