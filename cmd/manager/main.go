package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/alecpullen/local-email-manager/internal/config"
	"github.com/sirupsen/logrus"
)

func main() {
	logrus.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})

	cfg, err := config.Load("config/.env")
	if err != nil {
		logrus.Fatalf("failed to load config: %v", err)
	}

	logrus.Info("loaded %d accounts", len(cfg.Accounts))
	logrus.Info("Ollama: %s (%s)", cfg.OllamaURL, cfg.OllamaModel)
	logrus.Info("Signal socket: %s", cfg.SignalSocket)

	// TODO: Init database
	// TODO: Init Ollama client
	// TODO: Init Signal client
	// TODO: Init Gmail clients
	// TODO: Start polling goroutines

	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	logrus.Info("Email manager started. Press Ctrl+C to stop.")

	<-sigChan
	logrus.Info("Shutting down...")
	cancel()
}
