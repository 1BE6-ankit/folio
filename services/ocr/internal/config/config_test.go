package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	for _, k := range []string{"OCR_PORT", "OCR_PROVIDER", "OLLAMA_BASE_URL", "OLLAMA_TIMEOUT"} {
		t.Setenv(k, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != 8090 || cfg.Provider != ProviderOllama || cfg.OllamaBaseURL != "http://localhost:11434" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadK3dHostOllama(t *testing.T) {
	t.Setenv("OCR_PROVIDER", "MOCK")
	t.Setenv("OLLAMA_BASE_URL", "http://host.k3d.internal:11434/")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Provider != ProviderMock {
		t.Errorf("Provider = %q, want mock", cfg.Provider)
	}
	if cfg.OllamaBaseURL != "http://host.k3d.internal:11434" {
		t.Errorf("OllamaBaseURL = %q (trailing slash must be trimmed)", cfg.OllamaBaseURL)
	}
}

func TestLoadRejectsUnknownProvider(t *testing.T) {
	t.Setenv("OCR_PROVIDER", "tesseract")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for unknown provider")
	}
}
