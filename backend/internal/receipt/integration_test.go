package receipt

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveReceipts runs both engines against real images. It is skipped unless
// RECEIPT_IMAGES (comma-separated "path:CURRENCY") is set. The VLM engine runs
// only when OLLAMA_URL is also set; Tesseract needs the CLI on PATH.
func TestLiveReceipts(t *testing.T) {
	url := os.Getenv("OLLAMA_URL")
	if os.Getenv("RECEIPT_IMAGES") == "" {
		t.Skip("RECEIPT_IMAGES not set")
	}
	for _, spec := range strings.Split(os.Getenv("RECEIPT_IMAGES"), ",") {
		path, code, ok := strings.Cut(spec, ":")
		if !ok {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		engines := map[string]*Extractor{"tesseract": {}}
		if url != "" {
			engines["vlm"] = &Extractor{OllamaURL: url, Model: os.Getenv("OLLAMA_MODEL")}
		}
		for name, extractor := range engines {
			start := time.Now()
			result, err := extractor.Extract(context.Background(), data, code)
			elapsed := time.Since(start).Round(time.Millisecond)
			if err != nil {
				t.Logf("%s %s: error after %s: %v", path, name, elapsed, err)
				continue
			}
			out, _ := json.Marshal(struct {
				Engine, Merchant string
				Total            int64
				Currency         string
				Items            []ItemSuggestion
			}{result.Engine, result.SuggestedDescription, result.SuggestedAmountMinor, result.DetectedCurrency, result.Items})
			t.Logf("%s %s (%s): %s", path, name, elapsed, out)
		}
	}
}
