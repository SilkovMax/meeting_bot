package model

import (
	"errors"
	"time"
)

// ErrNotFound is returned by repository when row does not exist
var ErrNotFound = errors.New("not found")

// User represents telegram user
type User struct {
	ID        int64
	TgUserID  int64
	CreatedAt time.Time
}

// Meeting represents uploaded meeting
type Meeting struct {
	ID        int64
	UserID    int64
	FileName  string
	CreatedAt time.Time
}

// Task represents processing task
type Task struct {
	ID         int64
	MeetingID  int64
	Status     string
	Transcript string
	Summary    string
	ErrorMsg   string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// MeetingListItem for list command
type MeetingListItem struct {
	ID        int64
	CreatedAt time.Time
	Status    string
	Summary   string
}

// FoundMeeting for find command
type FoundMeeting struct {
	ID        int64
	CreatedAt time.Time
	Status    string
	Snippet   string
}

// task status
const (
	StatusCreated     = "created"
	StatusProcessing  = "processing"
	StatusTranscribed = "transcribed"
	StatusSummarized  = "summarized"
	StatusCompleted   = "completed"
	StatusFailed      = "failed"
)
