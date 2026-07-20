package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
)

type Config struct {
	Accounts      []Account
	OllamaURL     string
	OllamaModel   string
	SignalSocket  string
	DBPath        string
	PollInterval  int
	KnownServices map[string]string
	Blacklist     map[string]string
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

	knownServices, err := loadJSONMap("config/known_services.json")
	if err != nil {
		return nil, fmt.Errorf("loading known services: %w", err)
	}

	blacklist, err := loadJSONMap("config/blacklist_domains.json")
	if err != nil {
		return nil, fmt.Errorf("loading blacklist: %w", err)
	}

	return &Config{
		Accounts:      accounts,
		OllamaURL:     getEnv("OLLAMA_URL", "http://localhost:11434"),
		OllamaModel:   getEnv("OLLAMA_MODEL", "llama3.1:8b"),
		SignalSocket:  getEnv("SIGNAL_SOCKET", "/run/signal-cli/socket"),
		DBPath:        getEnv("DB_PATH", "data/email_manager.db"),
		PollInterval:  interval,
		KnownServices: knownServices,
		Blacklist:     blacklist,
	}, nil
}

func loadJSONMap(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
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
