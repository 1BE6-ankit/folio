package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png" // decoders for page transcoding
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/folio/folio/services/ocr/internal/receipt"
)

// OllamaConfig configures the local vision-model provider.
type OllamaConfig struct {
	BaseURL    string        // e.g. http://host.k3d.internal:11434
	Model      string        // e.g. qwen2.5vl:7b
	Timeout    time.Duration // per extraction
	Structured bool          // send a JSON schema as `format` (Ollama >= 0.5); else "json"
	HTTP       *http.Client
}

// Ollama extracts receipts with a local multimodal model via /api/chat.
type Ollama struct {
	cfg OllamaConfig

	mu        sync.Mutex
	checkedAt time.Time
	checkErr  error
}

// NewOllama returns the provider.
func NewOllama(cfg OllamaConfig) *Ollama {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 300 * time.Second
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{}
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	return &Ollama{cfg: cfg}
}

func (o *Ollama) Name() string { return "ollama:" + o.cfg.Model }

const systemPrompt = `You read photographed shop receipts (mostly German, also English and other European languages) and transcribe them into JSON.
Rules:
- Output one entry per printed row of the item section, top to bottom, in printed order. Do NOT add, merge, reorder or invent rows. Two identical rows are two purchases: keep both.
- "row": copy the ENTIRE printed row verbatim, left to right, exactly as one line of text — the product name AND the amount at the right edge of that same row, plus any tax letter (e.g. "Bio Blattspinat   1,99 A", "Preisvorteil   -0,50 A"). Never move an amount to a different row. Keep decimal commas and minus signs exactly as printed.
- Some products have an extra indented row underneath with quantity and unit price and NO amount of their own (e.g. "0,455 kg x 2,19 EUR/kg", "2 x 1,19"). Output such a row as its own entry with kind "detail", verbatim.
- "kind": "item" for products; "detail" for the quantity / unit-price rows above; "discount" for a price reduction that belongs to the product above (Rabatt, Preisvorteil, Aktion); "coupon" for a whole-basket discount or voucher; "deposit" for Pfand charged; "deposit_return" for Leergut / Pfandrückgabe; "ignore" for totals, subtotals, payment, change and VAT rows.
- Keep German abbreviations as printed (e.g. "ToiPa", "TaTü").
- Several images are consecutive photos of ONE long receipt. Lines visible in the overlap of two photos must appear only once. Set "page" to the 1-based photo number where the line appears.
- "merchant_name": the shop name at the top. "transaction_date": as printed. "currency": symbol or code as printed (e.g. "€", "EUR"). "total": the printed grand total as a string.
- "suggested_category": pick the best match from the provided category list, or null.
- "confidence": 0..1, how sure you are the line was read correctly.
Return only the JSON object.`

// responseSchema is the Ollama structured-output schema (amounts as strings).
var responseSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"merchant_name":    map[string]any{"type": "string"},
		"transaction_date": map[string]any{"type": "string"},
		"currency":         map[string]any{"type": "string"},
		"total":            map[string]any{"type": []string{"string", "null"}},
		"lines": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"row":                map[string]any{"type": "string"},
					"kind":               map[string]any{"type": "string", "enum": []string{"item", "detail", "discount", "coupon", "deposit", "deposit_return", "ignore"}},
					"page":               map[string]any{"type": "integer"},
					"suggested_category": map[string]any{"type": []string{"string", "null"}},
					"confidence":         map[string]any{"type": "number"},
				},
				"required": []string{"row", "kind", "page"},
			},
		},
	},
	"required": []string{"merchant_name", "transaction_date", "currency", "lines", "total"},
}

type chatMessage struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images,omitempty"`
}

type chatRequest struct {
	Model     string         `json:"model"`
	Messages  []chatMessage  `json:"messages"`
	Stream    bool           `json:"stream"`
	Format    any            `json:"format"`
	Options   map[string]any `json:"options"`
	KeepAlive string         `json:"keep_alive"`
}

type chatResponse struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
	Error string `json:"error"`
}

// Extract implements OCRProvider.
func (o *Ollama) Extract(ctx context.Context, images []ImageInput, hints []string) (*ExtractedReceipt, error) {
	content, err := o.extractRaw(ctx, images, hints)
	if err != nil {
		return nil, err
	}
	raw, err := ParseModelJSON(content)
	if err != nil {
		return nil, err
	}
	r := receipt.Normalize(raw, 0.8)
	return &r, nil
}

// extractRaw returns the model's reply text (JSON) for the pages.
func (o *Ollama) extractRaw(ctx context.Context, images []ImageInput, hints []string) (string, error) {
	if len(images) == 0 {
		return "", fmt.Errorf("%w: no images", ErrUnsupportedInput)
	}
	ctx, cancel := context.WithTimeout(ctx, o.cfg.Timeout)
	defer cancel()
	if err := o.ensureVisionModel(ctx); err != nil {
		return "", err
	}
	pages := make([]string, len(images))
	for i, img := range images {
		jpg, err := toJPEG(img)
		if err != nil {
			return "", err
		}
		pages[i] = base64.StdEncoding.EncodeToString(jpg)
	}
	user := fmt.Sprintf("Transcribe this receipt. It was photographed in %d image(s), in order.", len(images))
	if len(hints) > 0 {
		user += "\nCategory list for suggested_category:\n- " + strings.Join(hints, "\n- ")
	}
	var format any = "json"
	if o.cfg.Structured {
		format = responseSchema
	}
	body, _ := json.Marshal(chatRequest{
		Model: o.cfg.Model, Stream: false, Format: format, KeepAlive: "10m",
		Options:  map[string]any{"temperature": 0, "num_ctx": 8192},
		Messages: []chatMessage{{Role: "system", Content: systemPrompt}, {Role: "user", Content: user, Images: pages}},
	})
	var resp chatResponse
	if err := o.post(ctx, "/api/chat", body, &resp); err != nil {
		return "", err
	}
	return resp.Message.Content, nil
}

var fenceRe = regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)```")

// ParseModelJSON decodes the model reply, tolerating code fences or prose
// around the JSON object.
func ParseModelJSON(content string) (receipt.RawReceipt, error) {
	var raw receipt.RawReceipt
	s := strings.TrimSpace(content)
	if m := fenceRe.FindStringSubmatch(s); m != nil {
		s = strings.TrimSpace(m[1])
	}
	if i, j := strings.Index(s, "{"), strings.LastIndex(s, "}"); i >= 0 && j > i {
		s = s[i : j+1]
	}
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return raw, fmt.Errorf("%w: %v", ErrBadOutput, err)
	}
	return raw, nil
}

// ensureVisionModel checks (cached for 5 minutes) that the model exists and
// reports the "vision" capability, so a text-only model can never invent a
// plausible receipt from images it cannot see.
func (o *Ollama) ensureVisionModel(ctx context.Context) error {
	o.mu.Lock()
	// Successes are trusted for 5 minutes; failures only for 15 seconds, so an
	// `ollama pull` takes effect almost immediately.
	ttl := 5 * time.Minute
	if o.checkErr != nil {
		ttl = 15 * time.Second
	}
	if !o.checkedAt.IsZero() && time.Since(o.checkedAt) < ttl {
		err := o.checkErr
		o.mu.Unlock()
		return err
	}
	o.mu.Unlock()
	err := o.checkModel(ctx)
	if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrTimeout) {
		return err // transient: do not cache
	}
	o.mu.Lock()
	o.checkedAt, o.checkErr = time.Now(), err
	o.mu.Unlock()
	return err
}

// ModelStatus is reported on /healthz.
type ModelStatus struct {
	Reachable bool   `json:"reachable"`
	Model     string `json:"model"`
	Installed bool   `json:"installed"`
	Vision    bool   `json:"vision"`
	Error     string `json:"error,omitempty"`
}

// Status probes Ollama without caching (for health reporting).
func (o *Ollama) Status(ctx context.Context) ModelStatus {
	st := ModelStatus{Model: o.cfg.Model}
	err := o.checkModel(ctx)
	st.Reachable = !errors.Is(err, ErrUnavailable) && !errors.Is(err, ErrTimeout)
	st.Installed = st.Reachable && !errors.Is(err, ErrModelMissing)
	st.Vision = err == nil
	if err != nil {
		st.Error = err.Error()
	}
	return st
}

func (o *Ollama) checkModel(ctx context.Context) error {
	body, _ := json.Marshal(map[string]string{"model": o.cfg.Model})
	var show struct {
		Capabilities []string `json:"capabilities"`
	}
	err := o.post(ctx, "/api/show", body, &show)
	var he *httpStatusError
	if errors.As(err, &he) && he.status == http.StatusNotFound {
		return fmt.Errorf("%w: %q is not pulled in Ollama (run: ollama pull %s)", ErrModelMissing, o.cfg.Model, o.cfg.Model)
	}
	if err != nil {
		return err
	}
	if show.Capabilities == nil {
		return nil // older Ollama without capability reporting: trust the configuration
	}
	for _, c := range show.Capabilities {
		if c == "vision" {
			return nil
		}
	}
	return fmt.Errorf("%w: %q reports capabilities %v (needs \"vision\", e.g. qwen2.5vl:7b)", ErrNotVisionModel, o.cfg.Model, show.Capabilities)
}

type httpStatusError struct {
	status int
	body   string
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("ollama status %d: %s", e.status, e.body)
}

func (o *Ollama) post(ctx context.Context, path string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.cfg.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := o.cfg.HTTP.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%w: %v", ErrTimeout, err)
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if res.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w", &httpStatusError{status: res.StatusCode, body: truncate(string(data), 200)})
	}
	if res.StatusCode >= 500 {
		return fmt.Errorf("%w: %v", ErrUnavailable, &httpStatusError{status: res.StatusCode, body: truncate(string(data), 200)})
	}
	if res.StatusCode >= 400 {
		return fmt.Errorf("%w: %v", ErrBadOutput, &httpStatusError{status: res.StatusCode, body: truncate(string(data), 200)})
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: decode %s: %v", ErrBadOutput, path, err)
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// toJPEG transcodes a page (WebP / PNG / JPEG) into JPEG, which every Ollama
// vision backend decodes. PDFs are rejected: vision models need images.
func toJPEG(img ImageInput) ([]byte, error) {
	if bytes.HasPrefix(img.Data, []byte("%PDF-")) || img.ContentType == "application/pdf" {
		return nil, fmt.Errorf("%w: PDF receipts cannot be read by a vision model; attach photos instead", ErrUnsupportedInput)
	}
	if bytes.HasPrefix(img.Data, []byte{0xFF, 0xD8, 0xFF}) {
		return img.Data, nil
	}
	src, _, err := image.Decode(bytes.NewReader(img.Data))
	if err != nil {
		return nil, fmt.Errorf("%w: page %d is not a readable image: %v", ErrUnsupportedInput, img.PageOrder, err)
	}
	b := src.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(rgba, rgba.Bounds(), src, b.Min, draw.Over)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, rgba, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
