package config

import (
	"os"
	"testing"
	"time"
)

func setRequiredConfigEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("API_KEY", "test-key")
}

func TestLoadConfigUsesCodeDirectoryFromEnvironment(t *testing.T) {
	setRequiredConfigEnvironment(t)
	directory := t.TempDir()
	t.Setenv("CODE_DIRECTORY", directory)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig returned error: %v", err)
	}
	if cfg.CodeDirectory != directory {
		t.Fatalf("code directory = %q, want %q", cfg.CodeDirectory, directory)
	}
}

func TestLoadConfigDefaultsCodeDirectoryToCurrentDirectory(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("CODE_DIRECTORY", "")

	currentDirectory, err := os.Getwd()
	if err != nil {
		t.Fatalf("get current directory: %v", err)
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig returned error: %v", err)
	}
	if cfg.CodeDirectory != currentDirectory {
		t.Fatalf("code directory = %q, want current directory %q", cfg.CodeDirectory, currentDirectory)
	}
}

func TestLoadConfigUsesPortFromEnvironment(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("PORT", "9090")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Port != "9090" {
		t.Fatalf("expected port 9090, got %q", cfg.Port)
	}
}

func TestLoadConfigUsesDefaultPort(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("PORT", "")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Port != "8080" {
		t.Fatalf("expected default port 8080, got %q", cfg.Port)
	}
}

func TestLoadConfigUsesDefaultJobStoragePath(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("JOB_STORAGE_PATH", "")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig returned error: %v", err)
	}
	if cfg.JobStoragePath != "data/jobs.json" {
		t.Fatalf("job storage path = %q, want data/jobs.json", cfg.JobStoragePath)
	}
}

func TestLoadConfigUsesJobStoragePathFromEnvironment(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("JOB_STORAGE_PATH", "var/gateway-jobs.json")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig returned error: %v", err)
	}
	if cfg.JobStoragePath != "var/gateway-jobs.json" {
		t.Fatalf("job storage path = %q, want configured path", cfg.JobStoragePath)
	}
}

func TestLoadConfigDefaultsOpenCodeURLToUpstreamURL(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("OPENCODE_URL", "")
	t.Setenv("UPSTREAM_URL", "http://opencode:4096")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.OpenCodeURL != "http://opencode:4096" {
		t.Fatalf("OpenCode URL = %q, want upstream URL", cfg.OpenCodeURL)
	}
}

func TestLoadConfigUsesOpenCodeURLFromEnvironment(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("OPENCODE_URL", "http://opencode-service:4096")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.OpenCodeURL != "http://opencode-service:4096" {
		t.Fatalf("OpenCode URL = %q, want configured URL", cfg.OpenCodeURL)
	}
}

func TestLoadConfigRejectsInvalidPort(t *testing.T) {
	tests := []struct {
		name string
		port string
	}{
		{name: "not a number", port: "abc"},
		{name: "below minimum", port: "0"},
		{name: "above maximum", port: "70000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setRequiredConfigEnvironment(t)
			t.Setenv("PORT", tt.port)

			_, err := LoadConfig()
			if err == nil {
				t.Fatalf("expected error for PORT=%q", tt.port)
			}
		})
	}
}

func TestLoadConfigUsesDefaultProxyTimeout(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("PROXY_TIMEOUT", "")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.ProxyTimeout != 2*time.Second {
		t.Fatalf("expected default timeout 2s, got %v", cfg.ProxyTimeout)
	}
}

func TestLoadConfigUsesCustomProxyTimeout(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("PROXY_TIMEOUT", "500ms")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.ProxyTimeout != 500*time.Millisecond {
		t.Fatalf("expected timeout 500ms, got %v", cfg.ProxyTimeout)
	}
}

func TestLoadConfigRejectsInvalidProxyTimeout(t *testing.T) {
	tests := []struct {
		name    string
		timeout string
	}{
		{name: "not a duration", timeout: "abc"},
		{name: "zero", timeout: "0s"},
		{name: "negative", timeout: "-1s"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setRequiredConfigEnvironment(t)
			t.Setenv("PROXY_TIMEOUT", tt.timeout)

			_, err := LoadConfig()
			if err == nil {
				t.Fatalf("expected error for PROXY_TIMEOUT=%q", tt.timeout)
			}
		})
	}
}

func TestLoadConfigUsesAPIKeyFromEnvironment(t *testing.T) {
	t.Setenv("API_KEY", "configured-key")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.APIKey != "configured-key" {
		t.Fatalf("expected API key %q, got %q", "configured-key", cfg.APIKey)
	}
}

func TestLoadConfigRejectsMissingAPIKey(t *testing.T) {
	t.Setenv("API_KEY", "")

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error when API_KEY is empty")
	}
}

func TestLoadConfigUsesDefaultCommandConcurrency(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("COMMAND_CONCURRENCY", "")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.CommandConcurrency != 2 {
		t.Fatalf("expected default concurrency 2, got %d", cfg.CommandConcurrency)
	}
}

func TestLoadConfigUsesCustomCommandConcurrency(t *testing.T) {
	setRequiredConfigEnvironment(t)
	t.Setenv("COMMAND_CONCURRENCY", "5")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.CommandConcurrency != 5 {
		t.Fatalf("expected concurrency 5, got %d", cfg.CommandConcurrency)
	}
}

func TestLoadConfigRejectsInvalidCommandConcurrency(t *testing.T) {
	for _, value := range []string{"abc", "0", "-1"} {
		t.Run(value, func(t *testing.T) {
			setRequiredConfigEnvironment(t)
			t.Setenv("COMMAND_CONCURRENCY", value)

			if _, err := LoadConfig(); err == nil {
				t.Fatalf("expected error for COMMAND_CONCURRENCY=%q", value)
			}
		})
	}
}
