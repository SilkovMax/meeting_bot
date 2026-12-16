package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"meeting-bot/internal/model"
	"meeting-bot/internal/provider"
)

// domain errors for bot layer
var (
	ErrMeetingNotFound   = errors.New("meeting not found")
	ErrFileNotFound      = errors.New("file not found")
	ErrUnsupportedFormat = errors.New("unsupported file format")
	ErrNotReady          = errors.New("result not ready yet")
	ErrNotFailed         = errors.New("task is not failed")
	ErrQueueFull         = errors.New("queue is full, try again later")
)

// Queue accepts tasks for background processing
type Queue interface {
	Enqueue(taskID int64) error
}

// Store is what service needs from database
type Store interface {
	GetOrCreateUser(ctx context.Context, tgUserID int64) (model.User, error)
	CreateMeetingWithTask(ctx context.Context, userID int64, fileName string) (int64, int64, error)
	GetMeeting(ctx context.Context, userID int64, meetingID int64) (model.Meeting, error)
	ListMeetings(ctx context.Context, userID int64) ([]model.MeetingListItem, error)
	FindMeetings(ctx context.Context, userID int64, keyword string) ([]model.FoundMeeting, error)
	GetTaskByMeetingID(ctx context.Context, meetingID int64) (model.Task, error)
	ResetTask(ctx context.Context, taskID int64) error
}

// Service contains business logic
type Service struct {
	db     Store
	speech provider.SpeechClient
	llm    provider.LLMClient
	queue  Queue
}

// NewService creates service with dependencies
func NewService(db Store, speech provider.SpeechClient, llm provider.LLMClient, queue Queue) *Service {
	return &Service{db: db, speech: speech, llm: llm, queue: queue}
}

// allowed audio formats
var allowedFormats = map[string]bool{
	".mp3": true,
	".wav": true,
	".ogg": true,
	".oga": true,
	".m4a": true,
}

// EnsureUser registers user on first message
func (s *Service) EnsureUser(ctx context.Context, tgUserID int64) (model.User, error) {
	return s.db.GetOrCreateUser(ctx, tgUserID)
}

// LoadMeeting validates file, creates meeting with task and starts processing
func (s *Service) LoadMeeting(ctx context.Context, userID int64, filePath string) (int64, error) {
	if _, err := os.Stat(filePath); err != nil {
		return 0, ErrFileNotFound
	}
	ext := strings.ToLower(filepath.Ext(filePath))
	if !allowedFormats[ext] {
		return 0, ErrUnsupportedFormat
	}

	meetingID, taskID, err := s.db.CreateMeetingWithTask(ctx, userID, filePath)
	if err != nil {
		return 0, fmt.Errorf("create meeting: %w", err)
	}

	// task is in db, enqueue it for background processing
	if err := s.queue.Enqueue(taskID); err != nil {
		return meetingID, err
	}
	return meetingID, nil
}

// List returns user meetings
func (s *Service) List(ctx context.Context, userID int64) ([]model.MeetingListItem, error) {
	return s.db.ListMeetings(ctx, userID)
}

// Status returns task state of meeting, only if user owns it
func (s *Service) Status(ctx context.Context, userID int64, meetingID int64) (model.Task, error) {
	if _, err := s.db.GetMeeting(ctx, userID, meetingID); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return model.Task{}, ErrMeetingNotFound
		}
		return model.Task{}, err
	}
	task, err := s.db.GetTaskByMeetingID(ctx, meetingID)
	if err != nil {
		return model.Task{}, fmt.Errorf("get task: %w", err)
	}
	return task, nil
}

// Transcript returns meeting transcript, only if user owns it
func (s *Service) Transcript(ctx context.Context, userID int64, meetingID int64) (string, error) {
	task, err := s.Status(ctx, userID, meetingID)
	if err != nil {
		return "", err
	}
	if task.Transcript == "" {
		return "", ErrNotReady
	}
	return task.Transcript, nil
}

// Find searches keyword in user meetings
func (s *Service) Find(ctx context.Context, userID int64, keyword string) ([]model.FoundMeeting, error) {
	return s.db.FindMeetings(ctx, userID, keyword)
}

// Chat asks question about meeting material
func (s *Service) Chat(ctx context.Context, userID int64, meetingID int64, question string) (string, error) {
	task, err := s.Status(ctx, userID, meetingID)
	if err != nil {
		return "", err
	}
	if task.Transcript == "" {
		return "", ErrNotReady
	}
	material := task.Transcript + "\n" + task.Summary
	return s.llm.Answer(ctx, question, material)
}

// Retry restarts a failed task
func (s *Service) Retry(ctx context.Context, userID int64, meetingID int64) error {
	task, err := s.Status(ctx, userID, meetingID)
	if err != nil {
		return err
	}
	if task.Status != model.StatusFailed {
		return ErrNotFailed
	}
	if err := s.db.ResetTask(ctx, task.ID); err != nil {
		return fmt.Errorf("reset task: %w", err)
	}
	return s.queue.Enqueue(task.ID)
}
