package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
)

type Config struct {
	Accounts     []Account
	OllamaURL    string
	OllamaModel  string
	SignalSocket string
	DBPath       string
	PollInterval int
}

type Account struct {
	Name      string
	Email     string
	TokenFile string
}

func Load(path string) (*Config, error) {
	if err := godotenv.Load(path); err != nil {
		logrus.Warn("No .env file found")
	}
	accounts := parseAccounts()
	if len(accounts) == 0 {
		return nil, fmt.Errorf("No accounts found")
	}

	interval, _ := strconv.Atoi(getEnv("POLL_INTERVAL", "120"))

	return &Config{
		Accounts:     accounts,
		OllamaURL:    getEnv("OLLAMA_URL", "http://localhost:11434"),
		OllamaModel:  getEnv("OLLAMA_MODEL", "llama3.1:8b"),
		SignalSocket: getEnv("SIGNAL_SOCKET", "/run/signal-cli/socket"),
		DBPath:       getEnv("DB_PATH", "data/email_manager.db"),
		PollInterval: interval,
	}, nil
}

func parseAccounts() []Account {
	var accounts []Account
	for i := 1; ; i++ {
		email := os.Getenv(fmt.Sprintf("ACCOUNT_%d_EMAIL", i))
		if email == "" {
			break
		}
		accounts = append(accounts, Account{
			Name:      fmt.Sprintf("account%d", i),
			Email:     email,
			TokenFile: os.Getenv(fmt.Sprintf("ACCOUNT_%d_TOKEN", i)),
		})
	}
	return accounts
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
