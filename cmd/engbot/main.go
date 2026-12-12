package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"engbot/internal/bot"
	"engbot/internal/config"
	"engbot/internal/github"
	"engbot/internal/llm"
	"engbot/internal/store"
	"engbot/internal/telegram"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("engbot ")
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, err := store.OpenStore(ctx, cfg.DBPath)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	b := bot.NewBot(cfg, telegram.NewTelegram(cfg.TelegramToken), llm.NewLLM(cfg), st, github.NewGitHub(cfg))
	log.Printf("started: model=%s format=%s repo=%s branch=%s proxy=%s prompts=%s",
		cfg.GroqModel, cfg.GroqResponseFormat, cfg.GitHubRepo, cfg.GitHubBranch, config.ProxyInfo(), llm.PromptVersion)
	b.Run(ctx)
	log.Print("stopped")
}
