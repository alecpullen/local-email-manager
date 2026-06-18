package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/alecpullen/local-email-manager/internal/config"
	"github.com/alecpullen/local-email-manager/internal/gmail"
	"github.com/alecpullen/local-email-manager/internal/state"
	"github.com/sirupsen/logrus"
)

func main() {
	logrus.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})

	cfg, err := config.Load("config/.env")
	if err != nil {
		logrus.Fatalf("failed to load config: %v", err)
	}

	// Init database
	db, err := state.Open(cfg.DBPath)
	if err != nil {
		logrus.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	// purge old data on startup
	if err := db.PurgeOldData(); err != nil {
		logrus.Warnf("failed to purge old data: %v", err)
	}

	health, err := db.Health()
	if err != nil {
		logrus.Warnf("failed to check health: %v", err)
	} else {
		logrus.WithFields(health).Info("Database Initialised")
	}

	logrus.Infof("Loaded %d accounts", len(cfg.Accounts))
	logrus.Infof("Ollama: %s (%s)", cfg.OllamaURL, cfg.OllamaModel)
	logrus.Infof("Signal socket: %s", cfg.SignalSocket)

	// TEMP: Test OAuth for first account
	//account := cfg.Accounts[0]
	//auth, err := gmail.NewAuthenticator(account.Email, "config/credentials.json", db)
	//if err != nil {
	//	logrus.Fatalf("Failed to create authenticator: %v", err)
	//}
	//
	//ctx := context.Background()
	//srv, err := auth.GetService(ctx)
	//if err != nil {
	//	logrus.Fatalf("Failed to authenticate: %v", err)
	//}
	//
	//profile, err := srv.Users.GetProfile("me").Do()
	//if err != nil {
	//	logrus.Fatalf("Failed to get profile: %v", err)
	//}
	//
	//logrus.Infof("Authenticated! Email: %s, Messages: %d", profile.EmailAddress, profile.MessagesTotal)
	//

	// TEMP: Test Gmail client
	account := cfg.Accounts[0]
	client, err := gmail.NewClient(account.Name, account.Email, "config/credentials.json", db)
	if err != nil {
		logrus.Fatalf("failed to create client: %v", err)
	}

	ctx := context.Background()
	emails, err := client.Poll(ctx)
	if err != nil {
		logrus.Fatalf("failed to poll emails: %v", err)
	}

	logrus.Infof("Fetched %d emails", len(emails))
	for _, e := range emails {
		logrus.Infof("From: %s | Subject: %s | Domain: %s", e.Sender, e.Subject, e.SenderDomain)
	}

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
