package provider

import (
	"context"
	"fmt"
)

// CloudStub is the extension point for a commercial vision provider
// (Gemini Flash, OpenAI vision, Google Document AI). To implement one:
//
//  1. send the page images (JPEG) with the same instructions and JSON schema
//     as OllamaProvider (see systemPrompt / responseSchema in ollama.go);
//  2. decode the reply into receipt.RawReceipt (amounts as printed strings);
//  3. return receipt.Normalize(raw, confidence) — never let the model do
//     money arithmetic;
//  4. map transport errors onto ErrUnavailable / ErrTimeout / ErrBadOutput.
//
// Keep EU data residency in mind (e.g. Vertex AI in europe-west3).
type CloudStub struct{}

func (CloudStub) Name() string { return "cloud_stub" }

func (CloudStub) Extract(context.Context, []ImageInput, []string) (*ExtractedReceipt, error) {
	return nil, fmt.Errorf("%w: no commercial OCR provider is configured (OCR_PROVIDER=cloud_stub)", ErrNotImplemented)
}
