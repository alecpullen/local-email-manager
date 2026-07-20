package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/alecpullen/local-email-manager/internal/classifier"
	"github.com/alecpullen/local-email-manager/internal/config"
	"github.com/alecpullen/local-email-manager/internal/gmail"
	"github.com/alecpullen/local-email-manager/internal/models"
	"github.com/alecpullen/local-email-manager/internal/ollama"
	signalclient "github.com/alecpullen/local-email-manager/internal/signal"
	"github.com/alecpullen/local-email-manager/internal/state"
	"github.com/sirupsen/logrus"
)

func main() {
	logrus.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})

	cfg, err := config.Load("config/.env")
	if err != nil {
		logrus.Fatal(err)
	}

	db, err := state.Open(cfg.DBPath)
	if err != nil {
		logrus.Fatal(err)
	}
	defer db.Close()

	if err := db.PurgeOldData(); err != nil {
		logrus.Warn(err)
	}

	health, err := db.Health()
	if err != nil {
		logrus.WithError(err).Warn("failed to check database health")
	} else {
		logrus.WithFields(logrus.Fields(health)).Info("Database initialised")
	}

	logrus.WithField("count", len(cfg.Accounts)).Info("Accounts loaded")
	logrus.WithFields(logrus.Fields{
		"url":   cfg.OllamaURL,
		"model": cfg.OllamaModel,
	}).Info("Ollama configured")
	logrus.WithField("socket", cfg.SignalSocket).Info("Signal configured")

	ollamaClient := ollama.New(cfg.OllamaURL, cfg.OllamaModel)
	if err := ollamaClient.Ping(context.Background()); err != nil {
		logrus.WithError(err).Warn("Ollama not reachable")
	}

	signalClient := signalclient.NewClient(cfg.SignalSocket)

	engine := classifier.NewEngine(ollamaClient, cfg.KnownServices, cfg.Blacklist)
	formatter := classifier.NewFormatter()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	for _, acct := range cfg.Accounts {
		wg.Add(1)
		go func(account config.Account) {
			defer wg.Done()
			pollAccount(ctx, account, cfg, db, engine, formatter, signalClient)
		}(acct)
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	logrus.Info("Email manager started")
	<-sigChan
	logrus.Info("Shutting down...")
	cancel()
	wg.Wait()
}

func pollAccount(ctx context.Context, account config.Account, cfg *config.Config, db *state.DB, engine *classifier.Engine, formatter *classifier.Formatter, signalClient *signalclient.Client) {
	log := logrus.WithField("account", account.Email)
	ticker := time.NewTicker(time.Duration(cfg.PollInterval) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		client, err := gmail.NewClient(account.Name, account.Email, "config/credentials.json", db)
		if err != nil {
			log.WithError(err).Error("failed to create Gmail client")
			if err := db.RecordError(account.Email, err.Error()); err != nil {
				log.WithError(err).Error("failed to record error")
			}
			continue
		}

		emails, err := client.Poll(ctx)
		if err != nil {
			log.WithError(err).Error("failed to poll Gmail")
			if err := db.RecordError(account.Email, err.Error()); err != nil {
				log.WithError(err).Error("failed to record error")
			}
			continue
		}

		for _, email := range emails {
			processEmail(ctx, email, db, engine, formatter, signalClient)
		}
	}
}

func processEmail(ctx context.Context, email models.Email, db *state.DB, engine *classifier.Engine, formatter *classifier.Formatter, signalClient *signalclient.Client) {
	log := logrus.WithFields(logrus.Fields{
		"account": email.Account,
		"from":    email.Sender,
		"subject": email.Subject,
	})

	if ctx.Err() != nil {
		log.Debug("context cancelled, skipping email")
		return
	}

	duplicate, err := db.IsDuplicate(email.Account, email.ID)
	if err != nil {
		log.WithError(err).Error("duplicate check failed, treating as duplicate")
		return
	}
	if duplicate {
		log.Debug("skipping duplicate email")
		return
	}

	classification, err := engine.Classify(ctx, email)
	if err != nil {
		log.WithError(err).Error("classification failed")
		return
	}

	emailID, err := db.StoreEmail(email, *classification)
	if err != nil {
		log.WithError(err).Error("failed to store email")
		return
	}

	if classification.Action == "IGNORE" {
		log.WithField("action", "IGNORE").Info("ignoring email")
		return
	}

	// Rate limit: max 10 messages per account per hour per the plan
	recent, err := db.GetRecentAlerts(email.Account, 1)
	if err != nil {
		log.WithError(err).Warn("rate limit check failed")
	}
	if recent >= 10 {
		log.Warn("rate limit exceeded for account")
		return
	}

	message := formatter.Format(*classification)
	if message == "" {
		log.Warn("formatter produced empty message")
		return
	}

	// Dry-run mode: skip Signal sends
	if os.Getenv("DRY_RUN") == "1" || os.Getenv("DRY_RUN") == "true" {
		log.WithField("message", message).Info("DRY_RUN: would send")
		_ = db.MarkAlerted(emailID)
		return
	}

	if err := signalClient.Send(ctx, email.Account, message); err != nil {
		log.WithError(err).Error("Signal send failed")
		if err := db.LogSMS(emailID, email.Account, classification.Action, message, false, err.Error()); err != nil {
			log.WithError(err).Error("failed to log SMS failure")
		}
		return
	}

	if err := db.MarkAlerted(emailID); err != nil {
		log.WithError(err).Error("failed to mark alerted")
	}
	if err := db.LogSMS(emailID, email.Account, classification.Action, message, true, ""); err != nil {
		log.WithError(err).Error("failed to log SMS success")
	}
}
