// Package receipt turns a receipt photo into reviewable item suggestions.
// A self-hosted vision-language model (Ollama) is the primary engine; the
// Tesseract CLI with heuristic parsing is the fallback.
package receipt

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"log/slog"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	_ "image/jpeg"
	_ "image/png"

	"payup/internal/domain"
)

const (
	EngineVLM       = "vlm"
	EngineTesseract = "tesseract"

	maxItems            = 100
	maxDescriptionRunes = 120
	maxImagePixels      = 30_000_000
)

type ItemSuggestion struct {
	Description string `json:"description"`
	AmountMinor int64  `json:"amountMinor"`
}

type Result struct {
	Engine               string
	Text                 string
	SuggestedDescription string
	SuggestedAmountMinor int64
	Items                []ItemSuggestion
	// DetectedCurrency is the ISO code the model read from the receipt, if any.
	// It is a hint only; amounts are never converted.
	DetectedCurrency string
}

// Extractor scans receipt images. An empty OllamaURL skips the VLM and goes
// straight to Tesseract.
type Extractor struct {
	OllamaURL  string
	Model      string
	HTTPClient *http.Client

	// tesseract runs OCR on an image file; nil uses the tesseract CLI.
	tesseract func(ctx context.Context, path string) (string, error)
}

// Extract scans the image. Amounts are converted to minor units of
// currencyCode (the group currency).
func (e *Extractor) Extract(ctx context.Context, data []byte, currencyCode string) (Result, error) {
	currencyCode = strings.ToUpper(strings.TrimSpace(currencyCode))
	digits, err := domain.CurrencyDigits(currencyCode)
	if err != nil || currencyCode == "XXX" {
		return Result{}, fmt.Errorf("group currency is not a recognized ISO 4217 code")
	}
	extension, err := validateImage(data)
	if err != nil {
		return Result{}, err
	}

	if e.OllamaURL != "" {
		result, err := e.extractVLM(ctx, data, digits)
		if err == nil {
			slog.Info("receipt scanned", "engine", EngineVLM, "items", len(result.Items))
			return result, nil
		}
		if ctx.Err() != nil {
			return Result{}, fmt.Errorf("receipt scan timed out")
		}
		slog.Warn("receipt VLM scan failed; falling back to tesseract", "error", err)
	} else {
		slog.Info("OLLAMA_URL not set; scanning receipt with tesseract")
	}
	result, err := e.extractTesseract(ctx, data, extension, digits)
	if err != nil {
		return Result{}, err
	}
	slog.Info("receipt scanned", "engine", EngineTesseract, "items", len(result.Items))
	return result, nil
}

func validateImage(data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("receipt image is empty")
	}
	extension, ok := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
	}[http.DetectContentType(data[:min(512, len(data))])]
	if !ok {
		return "", fmt.Errorf("upload a JPEG or PNG receipt image")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("could not read receipt image")
	}
	if config.Width < 1 || config.Height < 1 || int64(config.Width) > maxImagePixels/int64(config.Height) {
		return "", fmt.Errorf("receipt image dimensions are too large")
	}
	return extension, nil
}

// normalizeItems is the shared server-side validation for both engines: it
// drops items with an empty description or non-positive amount, truncates long
// descriptions, and caps the item count.
func normalizeItems(items []ItemSuggestion) []ItemSuggestion {
	out := make([]ItemSuggestion, 0, len(items))
	for _, item := range items {
		description := cleanText(item.Description, maxDescriptionRunes)
		if description == "" || item.AmountMinor <= 0 {
			continue
		}
		out = append(out, ItemSuggestion{Description: description, AmountMinor: item.AmountMinor})
		if len(out) == maxItems {
			break
		}
	}
	return out
}

// cleanText collapses whitespace, removes control characters, and truncates to
// limit runes.
func cleanText(value string, limit int) string {
	value = strings.ToValidUTF8(value, "")
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
	value = strings.Join(strings.Fields(value), " ")
	if utf8.RuneCountInString(value) > limit {
		value = strings.TrimSpace(string([]rune(value)[:limit]))
	}
	return value
}

// ParseAmount converts a printed amount ("1,280", "¥1,280", "12.50", "12,50")
// to minor units for a currency with the given number of fraction digits.
// Negative, empty, and unparseable amounts return ok=false.
func ParseAmount(text string, digits int) (int64, bool) {
	if digits < 0 || digits > 6 {
		return 0, false
	}
	var number strings.Builder
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			number.WriteRune(r)
		case r >= '０' && r <= '９':
			number.WriteRune('0' + (r - '０'))
		case r == '.' || r == ',' || r == '．' || r == '，':
			number.WriteByte(map[rune]byte{'.': '.', ',': ',', '．': '.', '，': ','}[r])
		case r == '-' || r == '−' || r == '▲' || r == '△' || r == '(':
			if number.Len() == 0 {
				return 0, false
			}
		}
	}
	s := number.String()
	lastDot, lastComma := strings.LastIndexByte(s, '.'), strings.LastIndexByte(s, ',')
	decimalAt := -1
	switch {
	case lastDot >= 0 && lastComma >= 0:
		decimalAt = max(lastDot, lastComma)
	case lastDot >= 0 || lastComma >= 0:
		sep := byte('.')
		at := lastDot
		if lastComma >= 0 {
			sep, at = ',', lastComma
		}
		fractionLen := len(s) - at - 1
		switch {
		case strings.Count(s, string(sep)) > 1:
			// Repeated separator: thousands grouping, every group after the first has 3 digits.
			for _, group := range strings.Split(s, string(sep))[1:] {
				if len(group) != 3 {
					return 0, false
				}
			}
		case fractionLen == 3 && digits != 3:
			// "1,280" / "1.280": thousands grouping.
		default:
			decimalAt = at
		}
	}
	whole, fraction := s, ""
	if decimalAt >= 0 {
		whole, fraction = s[:decimalAt], s[decimalAt+1:]
	}
	whole = strings.NewReplacer(",", "", ".", "").Replace(whole)
	if strings.ContainsAny(fraction, ",.") || len(fraction) > digits || whole == "" && fraction == "" {
		return 0, false
	}
	fraction += strings.Repeat("0", digits-len(fraction))
	var minor int64
	for _, c := range whole + fraction {
		d := int64(c - '0')
		if minor > (1<<62-d)/10 {
			return 0, false
		}
		minor = minor*10 + d
	}
	return minor, minor > 0
}
