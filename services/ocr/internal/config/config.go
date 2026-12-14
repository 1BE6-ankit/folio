// Package config loads services/ocr runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Supported OCR_PROVIDER values.
const (
	ProviderOllama    = "ollama"
	ProviderMock      = "mock"
	ProviderCloudStub = "cloud_stub"
)

// Config holds all runtime settings for the OCR microservice.
type Config struct {
	Port          int
	LogLevel      string
	Provider      string
	OllamaBaseURL string
	OllamaModel   string
	OllamaTimeout time.Duration

	OllamaStructured bool   // JSON-schema structured outputs (Ollama >= 0.5)
	InternalToken    string // optional shared secret required from services/api
	MaxConcurrency   int    // parallel extractions (vision models are heavy)
	MaxRequestBytes  int64
}

// Load reads configuration from the environment, applying local-dev defaults.
func Load() (Config, error) {
	port := 8090
	if v := str("OCR_PORT", ""); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("config: OCR_PORT must be an integer: %w", err)
		}
		port = n
	}
	timeout := 300 * time.Second
	if v := str("OLLAMA_TIMEOUT", ""); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("config: OLLAMA_TIMEOUT must be a duration: %w", err)
		}
		timeout = d
	}
	provider := strings.ToLower(str("OCR_PROVIDER", ProviderOllama))
	switch provider {
	case ProviderOllama, ProviderMock, ProviderCloudStub:
	default:
		return Config{}, fmt.Errorf("config: unknown OCR_PROVIDER %q (want ollama|mock|cloud_stub)", provider)
	}
	structured := !strings.EqualFold(str("OLLAMA_STRUCTURED", "true"), "false")
	conc := 1
	if v := str("OCR_MAX_CONCURRENCY", ""); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 16 {
			return Config{}, fmt.Errorf("config: OCR_MAX_CONCURRENCY must be 1..16")
		}
		conc = n
	}
	return Config{
		OllamaStructured: structured,
		InternalToken:    str("OCR_INTERNAL_TOKEN", ""),
		MaxConcurrency:   conc,
		MaxRequestBytes:  80 << 20,
		Port:             port,
		LogLevel:         str("OCR_LOG_LEVEL", "info"),
		Provider:         provider,
		OllamaBaseURL:    strings.TrimRight(str("OLLAMA_BASE_URL", "http://localhost:11434"), "/"),
		OllamaModel:      str("OLLAMA_MODEL", "qwen2.5vl:7b"),
		OllamaTimeout:    timeout,
	}, nil
}

func str(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}
