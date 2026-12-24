package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	os.Clearenv()
	cfg := Load()

	if cfg.Workers != 2 {
		t.Errorf("expected default workers 2, got %d", cfg.Workers)
	}
	if cfg.TaskTimeout != 60*time.Second {
		t.Errorf("expected default timeout 60s, got %v", cfg.TaskTimeout)
	}
	if cfg.Provider != "mock" {
		t.Errorf("expected default provider 'mock', got %q", cfg.Provider)
	}
}

func TestLoadInvalidValuesFallback(t *testing.T) {
	os.Clearenv()
	// Устанавливаем заведомо невалидные значения
	os.Setenv("WORKERS", "abc")
	os.Setenv("TASK_TIMEOUT", "invalid-duration")
	os.Setenv("MOCK_FAIL", "not-a-bool")

	cfg := Load()

	if cfg.Workers != 2 {
		t.Errorf("expected fallback to 2, got %d", cfg.Workers)
	}
	if cfg.TaskTimeout != 60*time.Second {
		t.Errorf("expected fallback to 60s, got %v", cfg.TaskTimeout)
	}
	if cfg.MockFail != false {
		t.Errorf("expected fallback to false, got %v", cfg.MockFail)
	}
}

func TestLoadOverrides(t *testing.T) {
	os.Clearenv()
	os.Setenv("WORKERS", "5")
	os.Setenv("PROVIDER", "real")
	os.Setenv("MOCK_DELAY", "5s")

	cfg := Load()

	if cfg.Workers != 5 {
		t.Errorf("expected 5, got %d", cfg.Workers)
	}
	if cfg.Provider != "real" {
		t.Errorf("expected 'real', got %q", cfg.Provider)
	}
	if cfg.MockDelay != 5*time.Second {
		t.Errorf("expected 5s, got %v", cfg.MockDelay)

	}
}
