package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config  -  app settings from environment
type Config struct {
	DatabaseURL string
	BotToken    string
	Provider    string // mock/real
	Workers     int
	TaskTimeout time.Duration
	MockDelay   time.Duration
	MockFail    bool
}

// Load reads config from env with defaults
func Load() Config {
	return Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		BotToken:    os.Getenv("TG_BOT_TOKEN"),
		Provider:    getenv("PROVIDER", "mock", func(v string) (string, error) { return strings.ToLower(v), nil }),
		Workers:     getenv("WORKERS", 2, strconv.Atoi),
		TaskTimeout: getenv("TASK_TIMEOUT", 60*time.Second, time.ParseDuration),
		MockDelay:   getenv("MOCK_DELAY", 2*time.Second, time.ParseDuration),
		MockFail:    getenv("MOCK_FAIL", false, strconv.ParseBool),
	}
}

func getenv[T any](key string, def T, parse func(string) (T, error)) T {
	if v := os.Getenv(key); v != "" {
		if val, err := parse(v); err == nil {
			return val
		}
	}
	return def
}
