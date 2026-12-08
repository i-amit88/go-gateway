package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port               string
	UpstreamURL        string
	OpenCodeURL        string
	CodeDirectory      string
	ProxyTimeout       time.Duration
	CommandTimeout     time.Duration
	APIKey             string
	SessionStoragePath string
	JobStoragePath     string
	CommandConcurrency int
}

func LoadConfig() (Config, error) {
	portText := os.Getenv("PORT")
	upstreamURL := os.Getenv("UPSTREAM_URL")
	openCodeURL := os.Getenv("OPENCODE_URL")
	codeDirectory := os.Getenv("CODE_DIRECTORY")
	proxyTimeoutText := os.Getenv("PROXY_TIMEOUT")
	commandTimeoutText := os.Getenv("COMMAND_TIMEOUT")
	apiKey := os.Getenv("API_KEY")
	sessionStoragePath := os.Getenv("SESSION_STORAGE_PATH")
	jobStoragePath := os.Getenv("JOB_STORAGE_PATH")
	commandConcurrencyText := os.Getenv("COMMAND_CONCURRENCY")

	if commandConcurrencyText == "" {
		commandConcurrencyText = "2"
	}
	commandConcurrency, err := strconv.Atoi(commandConcurrencyText)
	if err != nil {
		return Config{}, fmt.Errorf(
			"invalid COMMAND_CONCURRENCY %q: %w",
			commandConcurrencyText,
			err,
		)
	}

	if commandConcurrency <= 0 {
		return Config{}, fmt.Errorf(
			"invalid COMMAND_CONCURRENCY %q: must be greater than zero",
			commandConcurrencyText,
		)
	}
	if sessionStoragePath == "" {
		sessionStoragePath = "data/sessions.json"
	}
	if jobStoragePath == "" {
		jobStoragePath = "data/jobs.json"
	}
	if portText == "" {
		portText = "8080"
	}
	if upstreamURL == "" {
		upstreamURL = "http://localhost:9090"
	}
	if openCodeURL == "" {
		openCodeURL = upstreamURL
	}
	if codeDirectory == "" {
		codeDirectory, err = os.Getwd()
		if err != nil {
			return Config{}, fmt.Errorf("get current working directory: %w", err)
		}
	}
	if proxyTimeoutText == "" {
		proxyTimeoutText = "2s"
	}
	if commandTimeoutText == "" {
		commandTimeoutText = "2m"
	}
	if apiKey == "" {
		return Config{}, fmt.Errorf("API_KEY must not be empty")
	}

	portNumber, err := strconv.Atoi(portText)
	if err != nil {
		return Config{}, fmt.Errorf("invalid PORT %q: %w", portText, err)
	}
	if portNumber < 1 || portNumber > 65535 {
		return Config{}, fmt.Errorf("invalid PORT %d: must be between 1 and 65535", portNumber)
	}

	proxyTimeout, err := time.ParseDuration(proxyTimeoutText)
	if err != nil {
		return Config{}, fmt.Errorf("invalid PROXY_TIMEOUT %q: %w", proxyTimeoutText, err)
	}
	if proxyTimeout <= 0 {
		return Config{}, fmt.Errorf("invalid PROXY_TIMEOUT %q: must be greater than zero", proxyTimeoutText)
	}

	commandTimeout, err := time.ParseDuration(commandTimeoutText)
	if err != nil {
		return Config{}, fmt.Errorf("invalid COMMAND_TIMEOUT %q: %w", commandTimeoutText, err)
	}
	if commandTimeout <= 0 {
		return Config{}, fmt.Errorf("invalid COMMAND_TIMEOUT %q: must be greater than zero", commandTimeoutText)
	}

	return Config{
		Port:               strconv.Itoa(portNumber),
		UpstreamURL:        upstreamURL,
		OpenCodeURL:        openCodeURL,
		CodeDirectory:      codeDirectory,
		ProxyTimeout:       proxyTimeout,
		CommandTimeout:     commandTimeout,
		SessionStoragePath: sessionStoragePath,
		JobStoragePath:     jobStoragePath,
		APIKey:             apiKey,
		CommandConcurrency: commandConcurrency,
	}, nil
}
