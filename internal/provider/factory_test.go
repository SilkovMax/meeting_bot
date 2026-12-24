package provider

import (
	"strings"
	"testing"
	"time"
)

func TestNewSpeech(t *testing.T) {
	client, err := NewSpeech("mock", 1*time.Second, false)
	if err != nil {
		t.Fatalf("unexpected error for mock: %v", err)
	}
	if client == nil {
		t.Fatal("expected client, got nil")
	}

	_, err = NewSpeech("real", 0, false)
	if err == nil || !strings.Contains(err.Error(), "real") {
		t.Errorf("expected error containing 'real', got: %v", err)
	}

	_, err = NewSpeech("unknown", 0, false)
	if err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Errorf("expected error containing 'unknown', got: %v", err)
	}
}

func TestNewLLM(t *testing.T) {
	client, err := NewLLM("mock", 2*time.Second, true)
	if err != nil {
		t.Fatalf("unexpected error for mock: %v", err)
	}
	if client == nil {
		t.Fatal("expected client, got nil")
	}

	_, err = NewLLM("real", 0, false)
	if err == nil || !strings.Contains(err.Error(), "real") {
		t.Errorf("expected error containing 'real', got: %v", err)
	}
}
