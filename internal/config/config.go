package config

import (
	"os"
	"strconv"
	"time"
)

// Config  -  app settings from environment
type Config struct {
	DatabaseURL string
	BotToken    string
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
		Workers:     getenvInt("WORKERS", 2),
		TaskTimeout: getenvDur("TASK_TIMEOUT", 60*time.Second),
		MockDelay:   getenvDur("MOCK_DELAY", 2*time.Second),
		MockFail:    getenvBool("MOCK_FAIL", false),
	}
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getenvDur(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func getenvBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}
