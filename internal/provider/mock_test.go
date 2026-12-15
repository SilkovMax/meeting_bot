package provider

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMockSpeechReturnsText(t *testing.T) {
	m := &MockSpeech{Delay: 0}
	text, err := m.Transcribe(context.Background(), "test.mp3")
	if err != nil {
		t.Fatal("unexpected error:", err)
	}
	if text == "" {
		t.Fatal("empty transcript")
	}
}

func TestMockSpeechCancel(t *testing.T) {
	m := &MockSpeech{Delay: time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel before call

	start := time.Now()
	_, err := m.Transcribe(ctx, "test.mp3")
	if !errors.Is(err, context.Canceled) {
		t.Fatal("want context.Canceled, got:", err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("cancel worked too slow")
	}
}

func TestMockSpeechTimeout(t *testing.T) {
	m := &MockSpeech{Delay: time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := m.Transcribe(ctx, "test.mp3")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("want DeadlineExceeded, got:", err)
	}
}

func TestMockSpeechFail(t *testing.T) {
	m := &MockSpeech{Delay: 0, Fail: true}
	_, err := m.Transcribe(context.Background(), "test.mp3")
	if err == nil {
		t.Fatal("want error, got nil")
	}
}

func TestMockLLMSummarize(t *testing.T) {
	m := &MockLLM{Delay: 0}
	text, err := m.Summarize(context.Background(), "some transcript")
	if err != nil {
		t.Fatal("unexpected error:", err)
	}
	if text == "" {
		t.Fatal("empty summary")
	}
}

func TestMockLLMAnswer(t *testing.T) {
	m := &MockLLM{Delay: 0}
	text, err := m.Answer(context.Background(), "when is release", "some material")
	if err != nil {
		t.Fatal("unexpected error:", err)
	}
	if !strings.Contains(text, "when is release") {
		t.Fatal("answer does not contain question")
	}
}

func TestMockLLMCancel(t *testing.T) {
	m := &MockLLM{Delay: time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := m.Summarize(ctx, "text")
	if !errors.Is(err, context.Canceled) {
		t.Fatal("want context.Canceled, got:", err)
	}
}
