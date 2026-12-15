package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"meeting-bot/internal/model"
)

// GetTask return task id
func (d *DB) GetTask(ctx context.Context, taskID int64) (model.Task, error) {
	var t model.Task
	err := d.Pool.QueryRow(ctx, `
		SELECT id, meeting_id, status, transcript, summary, error_msg, created_at, updated_at
		FROM tasks WHERE id = $1`, taskID).
		Scan(&t.ID, &t.MeetingID, &t.Status, &t.Transcript, &t.Summary, &t.ErrorMsg, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Task{}, model.ErrNotFound
	}
	if err != nil {
		return model.Task{}, err
	}
	return t, nil
}

// GetTaskByMeetingID return task meeting
func (d *DB) GetTaskByMeetingID(ctx context.Context, meetingID int64) (model.Task, error) {
	var t model.Task
	err := d.Pool.QueryRow(ctx, `
		SELECT id, meeting_id, status, transcript, summary, error_msg, created_at, updated_at
		FROM tasks WHERE meeting_id = $1`, meetingID).
		Scan(&t.ID, &t.MeetingID, &t.Status, &t.Transcript, &t.Summary, &t.ErrorMsg, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Task{}, model.ErrNotFound
	}
	if err != nil {
		return model.Task{}, err
	}
	return t, nil
}

// SetTaskStatus update status and updated_at
func (d *DB) SetTaskStatus(ctx context.Context, taskID int64, status string) error {
	_, err := d.Pool.Exec(ctx, `
		UPDATE tasks SET status = $2, updated_at = NOW() WHERE id = $1`, taskID, status)
	return err
}

// SaveTranscript save text and move to transcribed
func (d *DB) SaveTranscript(ctx context.Context, taskID int64, text string) error {
	_, err := d.Pool.Exec(ctx, `
		UPDATE tasks SET transcript = $2, status = 'transcribed', updated_at = NOW() WHERE id = $1`, taskID, text)
	return err
}

// SaveSummary save text and move to summarized
func (d *DB) SaveSummary(ctx context.Context, taskID int64, text string) error {
	_, err := d.Pool.Exec(ctx, `
		UPDATE tasks SET summary = $2, status = 'summarized', updated_at = NOW() WHERE id = $1`, taskID, text)
	return err
}

// SaveError save error text and move to failed
func (d *DB) SaveError(ctx context.Context, taskID int64, errMsg string) error {
	_, err := d.Pool.Exec(ctx, `
		UPDATE tasks SET error_msg = $2, status = 'failed', updated_at = NOW() WHERE id = $1`, taskID, errMsg)
	return err
}

// ListUnfinishedTasks returns ids of tasks not completed or failed
func (d *DB) ListUnfinishedTasks(ctx context.Context) ([]int64, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT id FROM tasks
		WHERE status IN ('created', 'processing', 'transcribed', 'summarized')
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ResetTask moves failed task back to created for retry
func (d *DB) ResetTask(ctx context.Context, taskID int64) error {
	_, err := d.Pool.Exec(ctx, `
		UPDATE tasks SET status = 'created', error_msg = '', updated_at = NOW() WHERE id = $1`, taskID)
	return err
}
