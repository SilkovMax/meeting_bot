package provider

import (
	"fmt"
	"time"
)

// NewSpeech selects speech client by config kind
func NewSpeech(kind string, delay time.Duration, fail bool) (SpeechClient, error) {
	switch kind {
	case "mock":
		return &MockSpeech{Delay: delay, Fail: fail}, nil
	case "real":
		return nil, fmt.Errorf("real speech client not work")
	default:
		return nil, fmt.Errorf("unknown provider kind %q", kind)
	}
}

// NewLLM selects llm client by config kind
func NewLLM(kind string, delay time.Duration, fail bool) (LLMClient, error) {
	switch kind {
	case "mock":
		return &MockLLM{Delay: delay, Fail: fail}, nil
	case "real":
		return nil, fmt.Errorf("real llm client not work")
	default:
		return nil, fmt.Errorf("unknown provider kind %q", kind)
	}
}
