package worker

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"meeting-bot/internal/model"
	"meeting-bot/internal/provider"
	"meeting-bot/internal/service"
)

//unit-tests worker-pool on fake data not DB

var _ Store = (*fakeStore)(nil)

type fakeStore struct {
	mu        sync.Mutex
	tasks     map[int64]model.Task
	meetings  map[int64]model.Meeting
	active    int
	maxActive int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		tasks:    map[int64]model.Task{},
		meetings: map[int64]model.Meeting{},
	}
}

func (f *fakeStore) addTask(taskID, meetingID int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tasks[taskID] = model.Task{ID: taskID, MeetingID: meetingID, Status: model.StatusCreated}
	f.meetings[meetingID] = model.Meeting{ID: meetingID, FileName: "test.mp3"}
}

func (f *fakeStore) GetTask(ctx context.Context, taskID int64) (model.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tasks[taskID]
	if !ok {
		return model.Task{}, model.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) GetMeetingByID(ctx context.Context, meetingID int64) (model.Meeting, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.meetings[meetingID]
	if !ok {
		return model.Meeting{}, model.ErrNotFound
	}
	return m, nil
}

func (f *fakeStore) SetTaskStatus(ctx context.Context, taskID int64, status string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[taskID]
	t.Status = status
	f.tasks[taskID] = t
	if status == model.StatusProcessing {
		f.active++
		if f.active > f.maxActive {
			f.maxActive = f.active
		}
	}
	if status == model.StatusCompleted {
		f.active--
	}
	return nil
}

func (f *fakeStore) SaveTranscript(ctx context.Context, taskID int64, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[taskID]
	t.Transcript = text
	t.Status = model.StatusTranscribed
	f.tasks[taskID] = t
	return nil
}

func (f *fakeStore) SaveSummary(ctx context.Context, taskID int64, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[taskID]
	t.Summary = text
	t.Status = model.StatusSummarized
	f.tasks[taskID] = t
	return nil
}

func (f *fakeStore) SaveError(ctx context.Context, taskID int64, errMsg string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[taskID]
	t.ErrorMsg = errMsg
	t.Status = model.StatusFailed
	f.tasks[taskID] = t
	f.active--
	return nil
}

func (f *fakeStore) ListUnfinishedTasks(ctx context.Context) ([]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []int64
	for id, t := range f.tasks {
		if t.Status != model.StatusCompleted && t.Status != model.StatusFailed {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (f *fakeStore) status(taskID int64) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tasks[taskID].Status
}

func (f *fakeStore) task(taskID int64) model.Task {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tasks[taskID]
}

func waitFor(t *testing.T, store *fakeStore, taskID int64, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if store.status(taskID) == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("task %d did not reach %s, got %s", taskID, want, store.status(taskID))
}

func TestWorker_CompletesTask(t *testing.T) {
	store := newFakeStore()
	speech := &provider.MockSpeech{Delay: 0}
	llm := &provider.MockLLM{Delay: 0}
	pool := NewPool(store, speech, llm, 1, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := pool.Start(ctx); err != nil {
		t.Fatal("start:", err)
	}
	store.addTask(1, 10)
	if err := pool.Enqueue(1); err != nil {
		t.Fatal("enqueue:", err)
	}

	waitFor(t, store, 1, model.StatusCompleted)
	cancel()
	pool.Wait()

	task := store.task(1)
	if task.Transcript == "" || task.Summary == "" {
		t.Fatalf("transcript/summary not saved: %+v", task)
	}
}

func TestWorker_SpeechError_Failed(t *testing.T) {
	store := newFakeStore()
	speech := &provider.MockSpeech{Delay: 0, Fail: true}
	llm := &provider.MockLLM{Delay: 0}
	pool := NewPool(store, speech, llm, 1, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := pool.Start(ctx); err != nil {
		t.Fatal("start:", err)
	}
	store.addTask(1, 10)
	if err := pool.Enqueue(1); err != nil {
		t.Fatal("enqueue:", err)
	}

	waitFor(t, store, 1, model.StatusFailed)
	cancel()
	pool.Wait()

	if got := store.task(1).ErrorMsg; !strings.Contains(got, "speech") {
		t.Fatalf("want speech error, got %q", got)
	}
}

func TestWorker_ConcurrencyLimit(t *testing.T) {
	store := newFakeStore()
	speech := &provider.MockSpeech{Delay: 30 * time.Millisecond}
	llm := &provider.MockLLM{Delay: 30 * time.Millisecond}
	workers := 2
	pool := NewPool(store, speech, llm, workers, 2*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	for i := int64(1); i <= 6; i++ {
		store.addTask(i, i*10)
	}
	// recovery picks up the 6 created tasks and enqueues them
	if err := pool.Start(ctx); err != nil {
		t.Fatal("start:", err)
	}
	for i := int64(1); i <= 6; i++ {
		waitFor(t, store, i, model.StatusCompleted)
	}
	cancel()
	pool.Wait()

	store.mu.Lock()
	max := store.maxActive
	store.mu.Unlock()
	if max > workers {
		t.Fatalf("max concurrent %d exceeds workers %d", max, workers)
	}
	if max == 0 {
		t.Fatal("no processing observed")
	}
}

func TestWorker_CancelStops(t *testing.T) {
	store := newFakeStore()
	speech := &provider.MockSpeech{Delay: time.Hour}
	llm := &provider.MockLLM{Delay: 0}
	pool := NewPool(store, speech, llm, 1, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	if err := pool.Start(ctx); err != nil {
		t.Fatal("start:", err)
	}
	store.addTask(1, 10)
	if err := pool.Enqueue(1); err != nil {
		t.Fatal("enqueue:", err)
	}

	waitFor(t, store, 1, model.StatusProcessing)
	cancel()

	done := make(chan struct{})
	go func() {
		pool.Wait()
		close(done)
	}()
	select {
	case <-done:
		// workers stopped, no leak
	case <-time.After(2 * time.Second):
		t.Fatal("workers did not stop after cancel")
	}
}

func TestEnqueue_QueueFull(t *testing.T) {
	store := newFakeStore()
	pool := NewPool(store, &provider.MockSpeech{}, &provider.MockLLM{}, 1, time.Second)
	// do not Start: nobody drains the queue, buffer stays full
	for i := 0; i < 100; i++ {
		if err := pool.Enqueue(int64(i)); err != nil {
			t.Fatalf("enqueue %d should succeed: %v", i, err)
		}
	}
	if err := pool.Enqueue(999); !errors.Is(err, service.ErrQueueFull) {
		t.Fatalf("want ErrQueueFull when buffer full, got %v", err)
	}
}

func TestEnqueue_AfterShutdown(t *testing.T) {
	store := newFakeStore()
	pool := NewPool(store, &provider.MockSpeech{}, &provider.MockLLM{}, 1, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	if err := pool.Start(ctx); err != nil {
		t.Fatal("start:", err)
	}
	cancel()
	pool.Wait() // sets stopped
	if err := pool.Enqueue(1); !errors.Is(err, service.ErrQueueFull) {
		t.Fatalf("want ErrQueueFull after shutdown, got %v", err)
	}
}
