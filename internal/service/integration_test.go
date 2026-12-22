package service

import (
	"context"
	"errors"
	"os"
	"testing"

	"meeting-bot/internal/model"
	"meeting-bot/internal/provider"
	"meeting-bot/internal/repository"
)

// noopQueue does nothing, integration tests focus on db not workers
type noopQueue struct{}

func (noopQueue) Enqueue(taskID int64) error { return nil }

func setupDB(t *testing.T) *repository.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set, skipping integration test")
	}
	if err := repository.RunMigrations(dsn, "../../migrations"); err != nil {
		t.Fatal("migrations:", err)
	}
	db, err := repository.NewDB(context.Background(), dsn)
	if err != nil {
		t.Fatal("connect:", err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Pool.Exec(context.Background(),
		"TRUNCATE tasks, meetings, users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatal("truncate:", err)
	}
	return db
}

func newIntegrationService(t *testing.T) (*Service, *repository.DB) {
	db := setupDB(t)
	svc := NewService(db, &provider.MockSpeech{}, &provider.MockLLM{}, noopQueue{})
	return svc, db
}

func TestIntegration_CreateMeetingAndTask(t *testing.T) {
	svc, db := newIntegrationService(t)
	ctx := context.Background()
	u, err := svc.EnsureUser(ctx, 100)
	if err != nil {
		t.Fatal("ensure user:", err)
	}
	path := tempFile(t, "test.mp3")
	meetingID, err := svc.LoadMeeting(ctx, u.ID, path)
	if err != nil {
		t.Fatal("load meeting:", err)
	}
	if _, err := db.GetMeeting(ctx, u.ID, meetingID); err != nil {
		t.Fatal("meeting not found:", err)
	}
	task, err := db.GetTaskByMeetingID(ctx, meetingID)
	if err != nil {
		t.Fatal("task not found:", err)
	}
	if task.Status != model.StatusCreated {
		t.Fatalf("want created, got %s", task.Status)
	}
}

func TestIntegration_SaveTranscriptSummary(t *testing.T) {
	svc, db := newIntegrationService(t)
	ctx := context.Background()
	u, _ := svc.EnsureUser(ctx, 100)
	path := tempFile(t, "test.mp3")
	meetingID, _ := svc.LoadMeeting(ctx, u.ID, path)
	task, _ := db.GetTaskByMeetingID(ctx, meetingID)

	if err := db.SaveTranscript(ctx, task.ID, "hello budget world"); err != nil {
		t.Fatal("save transcript:", err)
	}
	if err := db.SaveSummary(ctx, task.ID, "short summary"); err != nil {
		t.Fatal("save summary:", err)
	}
	got, _ := db.GetTaskByMeetingID(ctx, meetingID)
	if got.Transcript != "hello budget world" || got.Summary != "short summary" {
		t.Fatalf("texts not saved: %+v", got)
	}
	if got.Status != model.StatusSummarized {
		t.Fatalf("want summarized, got %s", got.Status)
	}
}

func TestIntegration_Search(t *testing.T) {
	svc, db := newIntegrationService(t)
	ctx := context.Background()
	u, _ := svc.EnsureUser(ctx, 100)
	path := tempFile(t, "test.mp3")
	meetingID, _ := svc.LoadMeeting(ctx, u.ID, path)
	task, _ := db.GetTaskByMeetingID(ctx, meetingID)
	if err := db.SaveTranscript(ctx, task.ID, "we decided to release on friday and review the budget"); err != nil {
		t.Fatal(err)
	}
	found, err := svc.Find(ctx, u.ID, "budget")
	if err != nil {
		t.Fatal("find:", err)
	}
	if len(found) != 1 {
		t.Fatalf("want 1 found, got %d", len(found))
	}
	none, err := svc.Find(ctx, u.ID, "nonexistentword")
	if err != nil {
		t.Fatal("find none:", err)
	}
	if len(none) != 0 {
		t.Fatalf("want 0 found, got %d", len(none))
	}
}

func TestIntegration_UserIsolation(t *testing.T) {
	svc, db := newIntegrationService(t)
	ctx := context.Background()
	u1, _ := svc.EnsureUser(ctx, 100)
	u2, _ := svc.EnsureUser(ctx, 200)
	path := tempFile(t, "test.mp3")
	meetingID, _ := svc.LoadMeeting(ctx, u1.ID, path)

	if _, err := svc.Status(ctx, u1.ID, meetingID); err != nil {
		t.Fatal("owner status:", err)
	}
	_, err := svc.Status(ctx, u2.ID, meetingID)
	if !errors.Is(err, ErrMeetingNotFound) {
		t.Fatalf("want ErrMeetingNotFound, got %v", err)
	}
	_, err = db.GetMeeting(ctx, u2.ID, meetingID)
	if !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("want model.ErrNotFound, got %v", err)
	}
}

func TestIntegration_ErrorToFailed(t *testing.T) {
	svc, db := newIntegrationService(t)
	ctx := context.Background()
	u, _ := svc.EnsureUser(ctx, 100)
	path := tempFile(t, "test.mp3")
	meetingID, _ := svc.LoadMeeting(ctx, u.ID, path)
	task, _ := db.GetTaskByMeetingID(ctx, meetingID)

	if err := db.SaveError(ctx, task.ID, "speech: connection refused"); err != nil {
		t.Fatal("save error:", err)
	}
	got, _ := db.GetTaskByMeetingID(ctx, meetingID)
	if got.Status != model.StatusFailed {
		t.Fatalf("want failed, got %s", got.Status)
	}
	if got.ErrorMsg != "speech: connection refused" {
		t.Fatalf("error msg not saved: %q", got.ErrorMsg)
	}
}

func TestIntegration_RetryResetsFailed(t *testing.T) {
	svc, db := newIntegrationService(t)
	ctx := context.Background()
	u, _ := svc.EnsureUser(ctx, 100)
	path := tempFile(t, "test.mp3")
	meetingID, _ := svc.LoadMeeting(ctx, u.ID, path)
	task, _ := db.GetTaskByMeetingID(ctx, meetingID)
	if err := db.SaveError(ctx, task.ID, "some error"); err != nil {
		t.Fatal(err)
	}

	if err := svc.Retry(ctx, u.ID, meetingID); err != nil {
		t.Fatal("retry:", err)
	}
	got, _ := db.GetTaskByMeetingID(ctx, meetingID)
	if got.Status != model.StatusCreated {
		t.Fatalf("want created after retry, got %s", got.Status)
	}
	if got.ErrorMsg != "" {
		t.Fatalf("error msg should be cleared, got %q", got.ErrorMsg)
	}
}
