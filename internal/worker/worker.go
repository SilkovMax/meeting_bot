package worker

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"meeting-bot/internal/model"
	"meeting-bot/internal/provider"
	"meeting-bot/internal/service"
)

// Store - contract DB what worker need from database
type Store interface {
	GetTask(ctx context.Context, taskID int64) (model.Task, error)
	GetMeetingByID(ctx context.Context, meetingID int64) (model.Meeting, error)
	SetTaskStatus(ctx context.Context, taskID int64, status string) error
	SaveTranscript(ctx context.Context, taskID int64, text string) error
	SaveSummary(ctx context.Context, taskID int64, text string) error
	SaveError(ctx context.Context, taskID int64, errMsg string) error
	ListUnfinishedTasks(ctx context.Context) ([]int64, error)
}

type Pool struct {
	db      Store
	speech  provider.SpeechClient
	llm     provider.LLMClient
	jobs    chan int64
	workers int
	timeout time.Duration
	wg      sync.WaitGroup
	stopped atomic.Bool
}

// NewPool creates worker pool with 100 tasks
func NewPool(db Store, speech provider.SpeechClient, llm provider.LLMClient, workers int, timeout time.Duration) *Pool {
	return &Pool{
		db:      db,
		speech:  speech,
		llm:     llm,
		jobs:    make(chan int64, 100),
		workers: workers,
		timeout: timeout,
	}
}

func (p *Pool) Enqueue(taskID int64) error {
	if p.stopped.Load() {
		return service.ErrQueueFull
	}
	select {
	case p.jobs <- taskID:
		return nil
	default:
		return service.ErrQueueFull
	}
}

// Start workers
func (p *Pool) Start(ctx context.Context) error {
	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		go p.worker(ctx)
	}

	ids, err := p.db.ListUnfinishedTasks(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		select {
		case p.jobs <- id:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	slog.Info("pool started", "workers", p.workers, "recovered", len(ids))
	return nil
}

// Wait all workers
func (p *Pool) Wait() {
	p.wg.Wait()
	p.stopped.Store(true)
}

func (p *Pool) worker(ctx context.Context) {
	defer p.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-p.jobs:
			p.process(ctx, id)
		}
	}
}

func (p *Pool) process(ctx context.Context, taskID int64) {
	taskCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	if err := p.db.SetTaskStatus(taskCtx, taskID, model.StatusProcessing); err != nil {
		slog.Error("set processing failed", "task", taskID, "error", err)
		return
	}

	task, err := p.db.GetTask(taskCtx, taskID)
	if err != nil {
		p.fail(ctx, taskID, "get task: "+err.Error())
		return
	}
	meeting, err := p.db.GetMeetingByID(taskCtx, task.MeetingID)
	if err != nil {
		p.fail(ctx, taskID, "get meeting: "+err.Error())
		return
	}

	transcript, err := p.speech.Transcribe(taskCtx, meeting.FileName)
	if err != nil {
		p.fail(ctx, taskID, "speech: "+err.Error())
		return
	}
	if err := p.db.SaveTranscript(taskCtx, taskID, transcript); err != nil {
		p.fail(ctx, taskID, "save transcript: "+err.Error())
		return
	}

	summary, err := p.llm.Summarize(taskCtx, transcript)
	if err != nil {
		p.fail(ctx, taskID, "llm: "+err.Error())
		return
	}
	if err := p.db.SaveSummary(taskCtx, taskID, summary); err != nil {
		slog.Error("save summary failed", "task", taskID, "error", err)
		return
	}

	if err := p.db.SetTaskStatus(taskCtx, taskID, model.StatusCompleted); err != nil {
		slog.Error("set completed failed", "task", taskID, "error", err)
		return
	}
	slog.Info("task completed", "task", taskID)

	if err := os.Remove(meeting.FileName); err != nil {
		slog.Error("remove file failed", "file", meeting.FileName, "error", err)
	}
}

func (p *Pool) fail(ctx context.Context, taskID int64, msg string) {
	if ctx.Err() != nil {
		// shutdown: leave status as is, recovery will re-queue on next start
		slog.Info("task interrupted", "task", taskID)
		return
	}
	saveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := p.db.SaveError(saveCtx, taskID, msg); err != nil {
		slog.Error("save error failed", "task", taskID, "error", err)
		return
	}
	slog.Error("task failed", "task", taskID, "reason", msg)
}
