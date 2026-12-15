package provider

import (
	"context"
	"errors"
	"time"
)

// mock texts
const mockTranscript = "Обсудили запуск проекта. Решили выпустить первую версию в пятницу. Иван готовит отчёт по бюджету. Коля проверит нагрузочные тесты."
const mockSummary = "Релиз в пятницу. Иван готовит отчёт по бюджету. Коля проверяет нагрузочные тесты."

// compile-time checks that mocks implement interfaces
var _ SpeechClient = (*MockSpeech)(nil)
var _ LLMClient = (*MockLLM)(nil)

type MockSpeech struct {
	Delay time.Duration
	Fail  bool
}

func (m *MockSpeech) Transcribe(ctx context.Context, filePath string) (string, error) {
	// mock ignores file, real client will read it
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(m.Delay):
	}
	if m.Fail {
		return "", errors.New("mock speech error")
	}
	return mockTranscript, nil
}

// MockLLM returns prepared summary and answers after delay
type MockLLM struct {
	Delay time.Duration
	Fail  bool
}

func (m *MockLLM) Summarize(ctx context.Context, text string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(m.Delay):
	}
	if m.Fail {
		return "", errors.New("mock llm error")
	}
	return mockSummary, nil
}

func (m *MockLLM) Answer(ctx context.Context, question string, material string) (string, error) {
	// mock ignores material, real client will send it as context
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(m.Delay):
	}
	if m.Fail {
		return "", errors.New("mock llm error")
	}
	return "mock answer for question: " + question, nil
}
