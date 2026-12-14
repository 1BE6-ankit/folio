package provider

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRealOllamaRawDump prints the raw model JSON for one fixture (debugging
// aid; opt-in like TestRealOllamaVision, plus FOLIO_TEST_OLLAMA_DUMP=1).
func TestRealOllamaRawDump(t *testing.T) {
	url, model := os.Getenv("FOLIO_TEST_OLLAMA_URL"), os.Getenv("FOLIO_TEST_OLLAMA_VISION_MODEL")
	if url == "" || model == "" || os.Getenv("FOLIO_TEST_OLLAMA_DUMP") != "1" {
		t.Skip("set FOLIO_TEST_OLLAMA_URL, FOLIO_TEST_OLLAMA_VISION_MODEL and FOLIO_TEST_OLLAMA_DUMP=1")
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contract", "fixtures", "penny-receipt.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	o := NewOllama(OllamaConfig{BaseURL: url, Model: model, Structured: true, Timeout: 5 * time.Minute})
	content, err := o.extractRaw(context.Background(), []ImageInput{{Data: b, ContentType: "image/jpeg"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(content)
}
