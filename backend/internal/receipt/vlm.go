package receipt

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	vlmTimeout     = 120 * time.Second
	maxVLMResponse = 1 << 20
)

const vlmPrompt = `You read shopping receipts. Look at the receipt image and extract data as JSON. The receipt may be in any language; keep text exactly as printed, do not translate.

Return:
- merchant: the store or restaurant name, or "" if unclear.
- currency: the ISO 4217 currency code if you can identify it from symbols or text (for example JPY, USD, EUR, CNY), otherwise "".
- items: only the purchased line items. For each give description (as printed), quantity (a number, 1 if not printed) and amount (the line total for that item exactly as printed, as a string such as "1,280" or "12.50").
- total: the grand total the customer pays, exactly as printed, as a string. "" if not found.

Do NOT include as items: store name or header text, address, phone numbers, dates or times, receipt/transaction/register/order numbers, tax registration IDs, subtotals, tax lines, totals, payment method lines, cash tendered, change, points, or discounts and coupons. Only real products or dishes that were bought. Never invent items that are not printed.`

var vlmSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"merchant": map[string]any{"type": "string"},
		"currency": map[string]any{"type": "string"},
		"items": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"description": map[string]any{"type": "string"},
					"quantity":    map[string]any{"type": "number"},
					"amount":      map[string]any{"type": "string"},
				},
				"required": []string{"description", "amount"},
			},
		},
		"total": map[string]any{"type": "string"},
	},
	"required": []string{"merchant", "currency", "items", "total"},
}

// flexString accepts a JSON string or number, since small models sometimes
// ignore the declared type.
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	if len(data) > 0 && data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	*f = flexString(n.String())
	return nil
}

type vlmOutput struct {
	Merchant string `json:"merchant"`
	Currency string `json:"currency"`
	Items    []struct {
		Description string     `json:"description"`
		Quantity    flexString `json:"quantity"`
		Amount      flexString `json:"amount"`
	} `json:"items"`
	Total flexString `json:"total"`
}

func (e *Extractor) extractVLM(ctx context.Context, data []byte, digits int) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, vlmTimeout)
	defer cancel()

	model := e.Model
	if model == "" {
		model = "qwen2.5vl:3b"
	}
	body, err := json.Marshal(map[string]any{
		"model":  model,
		"stream": false,
		"format": vlmSchema,
		"messages": []map[string]any{{
			"role":    "user",
			"content": vlmPrompt,
			"images":  []string{base64.StdEncoding.EncodeToString(data)},
		}},
		"options": map[string]any{"temperature": 0},
	})
	if err != nil {
		return Result{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(e.OllamaURL, "/")+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	client := e.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return Result{}, fmt.Errorf("ollama request failed: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxVLMResponse+1))
	if err != nil {
		return Result{}, fmt.Errorf("reading ollama response: %w", err)
	}
	if len(raw) > maxVLMResponse {
		return Result{}, fmt.Errorf("ollama response exceeded size limit")
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return Result{}, fmt.Errorf("ollama returned HTTP %d: %s", response.StatusCode, cleanText(string(raw), 200))
	}
	var envelope struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Result{}, fmt.Errorf("ollama response was not JSON: %w", err)
	}
	return parseVLMContent(envelope.Message.Content, digits)
}

// parseVLMContent validates the model's structured output and converts it to
// a Result. It errors (triggering the fallback) when the output is unusable.
func parseVLMContent(content string, digits int) (Result, error) {
	var output vlmOutput
	if err := json.Unmarshal([]byte(content), &output); err != nil {
		return Result{}, fmt.Errorf("model output was not valid JSON: %w", err)
	}
	items := make([]ItemSuggestion, 0, len(output.Items))
	for _, item := range output.Items {
		amount, ok := ParseAmount(string(item.Amount), digits)
		if !ok {
			continue
		}
		description := item.Description
		if quantity := strings.TrimSpace(string(item.Quantity)); quantity != "" && quantity != "1" && quantity != "1.0" && quantity != "0" {
			if len([]rune(quantity)) <= 6 {
				description += " ×" + quantity
			}
		}
		items = append(items, ItemSuggestion{Description: description, AmountMinor: amount})
	}
	items = normalizeItems(items)
	if len(items) == 0 {
		return Result{}, fmt.Errorf("model output contained no valid items")
	}
	result := Result{Engine: EngineVLM, Items: items, Text: strings.TrimSpace(content)}
	if total, ok := ParseAmount(string(output.Total), digits); ok {
		result.SuggestedAmountMinor = total
	} else {
		for _, item := range items {
			result.SuggestedAmountMinor += item.AmountMinor
		}
	}
	result.SuggestedDescription = cleanText(output.Merchant, maxDescriptionRunes)
	if result.SuggestedDescription == "" {
		result.SuggestedDescription = items[0].Description
	}
	if code := strings.ToUpper(strings.TrimSpace(output.Currency)); len(code) == 3 {
		result.DetectedCurrency = code
	}
	return result, nil
}
