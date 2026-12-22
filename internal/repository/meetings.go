package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"meeting-bot/internal/model"
)

// CreateMeetingWithTask create meeting and task in one transaction
func (d *DB) CreateMeetingWithTask(ctx context.Context, userID int64, fileName string) (int64, int64, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var meetingID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO meetings (user_id, file_name) VALUES ($1, $2)
		RETURNING id`, userID, fileName).Scan(&meetingID)
	if err != nil {
		return 0, 0, err
	}

	var taskID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO tasks (meeting_id) VALUES ($1)
		RETURNING id`, meetingID).Scan(&taskID)
	if err != nil {
		return 0, 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	return meetingID, taskID, nil
}

// GetMeeting return meeting only if it belongs to the user
func (d *DB) GetMeeting(ctx context.Context, userID int64, meetingID int64) (model.Meeting, error) {
	var m model.Meeting
	err := d.Pool.QueryRow(ctx, `
		SELECT id, user_id, file_name, created_at
		FROM meetings
		WHERE id = $2 AND user_id = $1`, userID, meetingID).
		Scan(&m.ID, &m.UserID, &m.FileName, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Meeting{}, model.ErrNotFound
	}
	if err != nil {
		return model.Meeting{}, err
	}
	return m, nil
}

// GetMeetingByID returns meeting by id, internal use without ownership check
func (d *DB) GetMeetingByID(ctx context.Context, meetingID int64) (model.Meeting, error) {
	var m model.Meeting
	err := d.Pool.QueryRow(ctx, `
		SELECT id, user_id, file_name, created_at
		FROM meetings WHERE id = $1`, meetingID).
		Scan(&m.ID, &m.UserID, &m.FileName, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Meeting{}, model.ErrNotFound
	}
	if err != nil {
		return model.Meeting{}, err
	}
	return m, nil
}

// ListMeetings return user meetings with task status and summary
func (d *DB) ListMeetings(ctx context.Context, userID int64) ([]model.MeetingListItem, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT m.id, m.created_at, t.status, t.summary
		FROM meetings m
		JOIN tasks t ON t.meeting_id = m.id
		WHERE m.user_id = $1
		ORDER BY m.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.MeetingListItem
	for rows.Next() {
		var it model.MeetingListItem
		if err := rows.Scan(&it.ID, &it.CreatedAt, &it.Status, &it.Summary); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// FindMeetings find keyword in transcript and summary
func (d *DB) FindMeetings(ctx context.Context, userID int64, keyword string) ([]model.FoundMeeting, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT m.id, m.created_at, t.status,
			LEFT(CASE WHEN t.summary <> '' THEN t.summary ELSE t.transcript END, 200) AS snippet
		FROM meetings m
		JOIN tasks t ON t.meeting_id = m.id
		WHERE m.user_id = $1
			AND (t.transcript ILIKE '%' || $2 || '%' OR t.summary ILIKE '%' || $2 || '%')
		ORDER BY m.id DESC`, userID, keyword)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.FoundMeeting
	for rows.Next() {
		var it model.FoundMeeting
		if err := rows.Scan(&it.ID, &it.CreatedAt, &it.Status, &it.Snippet); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}
