package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"meeting-bot/internal/bot"
	"meeting-bot/internal/config"
	"meeting-bot/internal/provider"
	"meeting-bot/internal/repository"
	"meeting-bot/internal/service"
	"meeting-bot/internal/worker"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	cfg := config.Load()
	if cfg.DatabaseURL == "" {
		slog.Error("DATABASE_URL is not set")
		os.Exit(1)
	}
	if cfg.BotToken == "" {
		slog.Error("TG_BOT_TOKEN is not set")
		os.Exit(1)
	}

	if err := repository.RunMigrations(cfg.DatabaseURL, "migrations"); err != nil {
		slog.Error("migrations failed", "error", err)
		os.Exit(1)
	}
	db, err := repository.NewDB(context.Background(), cfg.DatabaseURL)
	if err != nil {
		slog.Error("db connect failed", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	speech := &provider.MockSpeech{Delay: cfg.MockDelay, Fail: cfg.MockFail}
	llm := &provider.MockLLM{Delay: cfg.MockDelay, Fail: cfg.MockFail}
	pool := worker.NewPool(db, speech, llm, cfg.Workers, cfg.TaskTimeout)
	svc := service.NewService(db, speech, llm, pool)

	bt, err := bot.New(cfg.BotToken, svc)
	if err != nil {
		slog.Error("bot create failed", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := pool.Start(ctx); err != nil {
		slog.Error("pool start failed", "error", err)
		os.Exit(1)
	}
	go bt.Start()
	slog.Info("bot started")

	// wait for shutdown signal
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig

	// graceful shutdown: stop bot, cancel tasks, wait workers
	slog.Info("shutting down")
	bt.Stop()
	cancel()
	pool.Wait()
	slog.Info("shutdown done")
}
