package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"meeting-bot/internal/model"
	"meeting-bot/internal/provider"
)

// fakeStore implements Store with in-memory data
type fakeStore struct {
	users       map[int64]model.User
	meetings    map[int64]model.Meeting
	tasksByMeet map[int64]model.Task
	tasksByID   map[int64]int64
	nextUser    int64
	nextMeeting int64
	nextTask    int64
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:       map[int64]model.User{},
		meetings:    map[int64]model.Meeting{},
		tasksByMeet: map[int64]model.Task{},
		tasksByID:   map[int64]int64{},
	}
}

func (f *fakeStore) GetOrCreateUser(ctx context.Context, tgUserID int64) (model.User, error) {
	if u, ok := f.users[tgUserID]; ok {
		return u, nil
	}
	f.nextUser++
	u := model.User{ID: f.nextUser, TgUserID: tgUserID}
	f.users[tgUserID] = u
	return u, nil
}

func (f *fakeStore) CreateMeetingWithTask(ctx context.Context, userID int64, fileName string) (int64, int64, error) {
	f.nextMeeting++
	mid := f.nextMeeting
	f.nextTask++
	tid := f.nextTask
	f.meetings[mid] = model.Meeting{ID: mid, UserID: userID, FileName: fileName}
	f.tasksByMeet[mid] = model.Task{ID: tid, MeetingID: mid, Status: model.StatusCreated}
	f.tasksByID[tid] = mid
	return mid, tid, nil
}

func (f *fakeStore) GetMeeting(ctx context.Context, userID int64, meetingID int64) (model.Meeting, error) {
	m, ok := f.meetings[meetingID]
	if !ok || m.UserID != userID {
		return model.Meeting{}, model.ErrNotFound
	}
	return m, nil
}

func (f *fakeStore) ListMeetings(ctx context.Context, userID int64) ([]model.MeetingListItem, error) {
	var items []model.MeetingListItem
	for _, m := range f.meetings {
		if m.UserID == userID {
			t := f.tasksByMeet[m.ID]
			items = append(items, model.MeetingListItem{ID: m.ID, Status: t.Status, Summary: t.Summary})
		}
	}
	return items, nil
}

func (f *fakeStore) FindMeetings(ctx context.Context, userID int64, keyword string) ([]model.FoundMeeting, error) {
	var items []model.FoundMeeting
	for _, m := range f.meetings {
		if m.UserID != userID {
			continue
		}
		t := f.tasksByMeet[m.ID]
		if strings.Contains(t.Transcript, keyword) || strings.Contains(t.Summary, keyword) {
			items = append(items, model.FoundMeeting{ID: m.ID, Status: t.Status})
		}
	}
	return items, nil
}

func (f *fakeStore) GetTaskByMeetingID(ctx context.Context, meetingID int64) (model.Task, error) {
	t, ok := f.tasksByMeet[meetingID]
	if !ok {
		return model.Task{}, model.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) ResetTask(ctx context.Context, taskID int64) error {
	mid, ok := f.tasksByID[taskID]
	if !ok {
		return model.ErrNotFound
	}
	t := f.tasksByMeet[mid]
	t.Status = model.StatusCreated
	t.ErrorMsg = ""
	f.tasksByMeet[mid] = t
	return nil
}

// fakeQueue records enqueued task ids
type fakeQueue struct {
	ids []int64
}

func (q *fakeQueue) Enqueue(taskID int64) error {
	q.ids = append(q.ids, taskID)
	return nil
}

// newTestService builds service with fakes
func newTestService() (*Service, *fakeStore, *fakeQueue) {
	store := newFakeStore()
	queue := &fakeQueue{}
	llm := &provider.MockLLM{Delay: 0}
	svc := NewService(store, nil, llm, queue)
	return svc, store, queue
}

func tempFile(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal("write temp file:", err)
	}
	return path
}

func TestEnsureUser(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()
	u1, err := svc.EnsureUser(ctx, 100)
	if err != nil {
		t.Fatal("ensure user:", err)
	}
	u2, err := svc.EnsureUser(ctx, 100)
	if err != nil {
		t.Fatal("ensure user second:", err)
	}
	if u1.ID != u2.ID {
		t.Fatalf("same tg user should map to same user, got %d and %d", u1.ID, u2.ID)
	}
}

func TestLoadMeeting_CreatesAndEnqueues(t *testing.T) {
	svc, store, queue := newTestService()
	ctx := context.Background()
	u, _ := svc.EnsureUser(ctx, 100)
	path := tempFile(t, "test.mp3")

	meetingID, err := svc.LoadMeeting(ctx, u.ID, path)
	if err != nil {
		t.Fatal("load meeting:", err)
	}
	if meetingID == 0 {
		t.Fatal("expected non-zero meeting id")
	}
	if len(queue.ids) != 1 {
		t.Fatalf("expected 1 enqueued task, got %d", len(queue.ids))
	}
	if _, ok := store.tasksByMeet[meetingID]; !ok {
		t.Fatal("task not linked to meeting")
	}
}

func TestLoadMeeting_FileNotFound(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()
	u, _ := svc.EnsureUser(ctx, 100)
	dir := t.TempDir()
	missing := filepath.Join(dir, "nope.mp3")
	_, err := svc.LoadMeeting(ctx, u.ID, missing)
	if !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("want ErrFileNotFound, got %v", err)
	}
}

func TestLoadMeeting_UnsupportedFormat(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()
	u, _ := svc.EnsureUser(ctx, 100)
	path := tempFile(t, "notes.txt")
	_, err := svc.LoadMeeting(ctx, u.ID, path)
	if !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("want ErrUnsupportedFormat, got %v", err)
	}
}

func TestStatus_OtherUser_NotFound(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()
	u1, _ := svc.EnsureUser(ctx, 100)
	u2, _ := svc.EnsureUser(ctx, 200)
	path := tempFile(t, "test.mp3")
	meetingID, err := svc.LoadMeeting(ctx, u1.ID, path)
	if err != nil {
		t.Fatal("load meeting:", err)
	}
	_, err = svc.Status(ctx, u2.ID, meetingID)
	if !errors.Is(err, ErrMeetingNotFound) {
		t.Fatalf("want ErrMeetingNotFound, got %v", err)
	}
}

func TestRetry_OnlyFailed(t *testing.T) {
	svc, store, _ := newTestService()
	ctx := context.Background()
	u, _ := svc.EnsureUser(ctx, 100)
	path := tempFile(t, "test.mp3")
	meetingID, _ := svc.LoadMeeting(ctx, u.ID, path)

	err := svc.Retry(ctx, u.ID, meetingID)
	if !errors.Is(err, ErrNotFailed) {
		t.Fatalf("want ErrNotFailed, got %v", err)
	}

	task := store.tasksByMeet[meetingID]
	task.Status = model.StatusFailed
	store.tasksByMeet[meetingID] = task

	if err := svc.Retry(ctx, u.ID, meetingID); err != nil {
		t.Fatal("retry failed task:", err)
	}
	if got := store.tasksByMeet[meetingID].Status; got != model.StatusCreated {
		t.Fatalf("after retry status should be created, got %s", got)
	}
}

func TestChat_NotReady(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()
	u, _ := svc.EnsureUser(ctx, 100)
	path := tempFile(t, "test.mp3")
	meetingID, _ := svc.LoadMeeting(ctx, u.ID, path)
	_, err := svc.Chat(ctx, u.ID, meetingID, "what was decided")
	if !errors.Is(err, ErrNotReady) {
		t.Fatalf("want ErrNotReady, got %v", err)
	}
}
