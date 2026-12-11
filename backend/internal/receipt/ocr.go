package receipt

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"math"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	_ "image/jpeg"
	_ "image/png"

	"golang.org/x/text/currency"
	"payup/internal/domain"
)

var (
	amountPattern = regexp.MustCompile(`(?i)(?:[$€£¥￥]\s*)?(\d{1,3}(?:,\d{3})*|\d+)(?:\.(\d{1,3}))?(?:\s*(?:USD|EUR|GBP|JPY|CNY))?`)
	totalPattern  = regexp.MustCompile(`(?i)(?:subtotal|grand\s*total|total|amount\s*due|balance\s*due|合計|総計|小計|合算|合计|总计|小计|应付|实付|总额)`)
)

type ItemSuggestion struct {
	Description string `json:"description"`
	AmountMinor int64  `json:"amountMinor"`
}

type Result struct {
	Text                 string
	SuggestedDescription string
	SuggestedAmountMinor int64
	Items                []ItemSuggestion
}

type limitedOutput struct {
	bytes.Buffer
	overflow bool
}

func (b *limitedOutput) Write(value []byte) (int, error) {
	const maxOutput = 256 << 10
	if b.Len()+len(value) > maxOutput {
		b.overflow = true
		return 0, fmt.Errorf("OCR output exceeded size limit")
	}
	return b.Buffer.Write(value)
}

func Extract(ctx context.Context, data []byte, currencyCode, language string) (Result, error) {
	if len(data) == 0 {
		return Result{}, fmt.Errorf("receipt image is empty")
	}
	currencyCode = strings.ToUpper(strings.TrimSpace(currencyCode))
	unit, err := currency.ParseISO(currencyCode)
	if err != nil || currencyCode == "XXX" {
		return Result{}, fmt.Errorf("group currency is not a recognized ISO 4217 code")
	}
	tesseractLanguage, err := languageFor(language)
	if err != nil {
		return Result{}, err
	}
	contentType := http.DetectContentType(data[:min(512, len(data))])
	extension, ok := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
	}[contentType]
	if !ok {
		return Result{}, fmt.Errorf("upload a JPEG or PNG receipt image")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("could not read receipt image")
	}
	if config.Width < 1 || config.Height < 1 || int64(config.Width) > 30_000_000/int64(config.Height) {
		return Result{}, fmt.Errorf("receipt image dimensions are too large")
	}

	file, err := os.CreateTemp("", "payup-receipt-*"+extension)
	if err != nil {
		return Result{}, err
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err := file.Write(data); err != nil {
		file.Close()
		return Result{}, err
	}
	if err := file.Close(); err != nil {
		return Result{}, err
	}

	command := exec.CommandContext(ctx, "tesseract", path, "stdout", "-l", tesseractLanguage)
	var output limitedOutput
	command.Stdout = &output
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return Result{}, fmt.Errorf("receipt OCR timed out")
		}
		if output.overflow {
			return Result{}, fmt.Errorf("OCR output was too large; use a clearer receipt image")
		}
		return Result{}, fmt.Errorf("receipt OCR failed: %w", err)
	}
	text := strings.TrimSpace(output.String())
	if text == "" {
		return Result{}, fmt.Errorf("no text was found; try a clearer receipt image")
	}
	result := Result{
		Text: text, SuggestedDescription: firstLine(text),
		Items: itemSuggestions(text, unit.String()),
	}
	if amount, ok := amountCandidate(text, unit.String()); ok {
		result.SuggestedAmountMinor = amount
	}
	return result, nil
}

func languageFor(language string) (string, error) {
	switch language {
	case "", "en":
		return "eng", nil
	case "ja":
		return "eng+jpn", nil
	case "zh-Hans":
		return "eng+chi_sim", nil
	case "zh-Hant":
		return "eng+chi_tra", nil
	default:
		return "", fmt.Errorf("choose English, Japanese, Simplified Chinese, or Traditional Chinese OCR")
	}
}

func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

func amountCandidate(text, currencyCode string) (int64, bool) {
	var total int64
	foundTotal := false
	for _, line := range strings.Split(text, "\n") {
		if !totalPattern.MatchString(line) {
			continue
		}
		if amount, ok := lastAmountInLine(line, currencyCode); ok {
			total = amount
			foundTotal = true
		}
	}
	if foundTotal {
		return total, true
	}

	var amount int64
	foundAmount := false
	for _, line := range strings.Split(text, "\n") {
		if candidate, ok := lastAmountInLine(line, currencyCode); ok {
			amount = candidate
			foundAmount = true
		}
	}
	return amount, foundAmount
}

func lastAmountInLine(line, currencyCode string) (int64, bool) {
	matches := amountPattern.FindAllStringSubmatchIndex(line, -1)
	if len(matches) == 0 {
		return 0, false
	}
	match := matches[len(matches)-1]
	if match[0] > 0 && line[match[0]-1] == ',' {
		return 0, false
	}
	fraction := ""
	if match[4] >= 0 {
		fraction = line[match[4]:match[5]]
	}
	return parseAmount(line[match[2]:match[3]], fraction, currencyCode)
}

func parseAmount(wholeText, fractionText, currencyCode string) (int64, bool) {
	unit, err := currency.ParseISO(currencyCode)
	if err != nil {
		return 0, false
	}
	digits, err := domain.CurrencyDigits(unit.String())
	if err != nil {
		return 0, false
	}
	if len(fractionText) > digits {
		return 0, false
	}
	whole, err := strconv.ParseInt(strings.ReplaceAll(wholeText, ",", ""), 10, 64)
	if err != nil {
		return 0, false
	}
	factor := int64(math.Pow10(digits))
	fractionText += strings.Repeat("0", digits-len(fractionText))
	var fraction int64
	if fractionText != "" {
		fraction, err = strconv.ParseInt(fractionText, 10, 64)
		if err != nil {
			return 0, false
		}
	}
	if whole > (math.MaxInt64-fraction)/factor {
		return 0, false
	}
	return whole*factor + fraction, true
}

func itemSuggestions(text, currencyCode string) []ItemSuggestion {
	items := make([]ItemSuggestion, 0)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || totalPattern.MatchString(line) {
			continue
		}
		match := amountPattern.FindAllStringSubmatchIndex(line, -1)
		if len(match) == 0 {
			continue
		}
		last := match[len(match)-1]
		fraction := ""
		if last[4] >= 0 {
			fraction = line[last[4]:last[5]]
		}
		amount, ok := parseAmount(line[last[2]:last[3]], fraction, currencyCode)
		if !ok || amount <= 0 {
			continue
		}
		description := strings.TrimSpace(strings.TrimRight(line[:last[0]], " :：-–—·"))
		if len([]rune(description)) > 160 || !hasLetter(description) {
			continue
		}
		items = append(items, ItemSuggestion{Description: description, AmountMinor: amount})
		if len(items) == 50 {
			break
		}
	}
	return items
}

func hasLetter(value string) bool {
	for _, char := range value {
		if unicode.IsLetter(char) {
			return true
		}
	}
	return false
}
