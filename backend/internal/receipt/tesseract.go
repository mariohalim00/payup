package receipt

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"unicode"
)

// tesseractLanguages lets one run recognize English, Japanese, and Chinese
// without asking the user which language the receipt is in.
const tesseractLanguages = "eng+jpn+chi_sim+chi_tra"

const maxOCROutput = 256 << 10

type limitedOutput struct {
	bytes.Buffer
	overflow bool
}

func (b *limitedOutput) Write(value []byte) (int, error) {
	if b.Len()+len(value) > maxOCROutput {
		b.overflow = true
		return 0, fmt.Errorf("OCR output exceeded size limit")
	}
	return b.Buffer.Write(value)
}

func (e *Extractor) extractTesseract(ctx context.Context, data []byte, extension string, digits int) (Result, error) {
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
	run := e.tesseract
	if run == nil {
		run = runTesseract
	}
	text, err := run(ctx, path)
	if err != nil {
		return Result{}, err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return Result{}, fmt.Errorf("no text was found; try a clearer receipt image")
	}
	text = normalizeOCRText(text)
	items, total := parseReceiptText(text, digits)
	result := Result{Engine: EngineTesseract, Text: text, Items: normalizeItems(items), SuggestedAmountMinor: total}
	if result.SuggestedAmountMinor == 0 {
		for _, item := range result.Items {
			result.SuggestedAmountMinor += item.AmountMinor
		}
	}
	result.SuggestedDescription = firstLine(text)
	return result, nil
}

// runTesseract uses page segmentation mode 4 (a single column of text of
// variable sizes), which suits the label/price rows of a receipt.
func runTesseract(ctx context.Context, path string) (string, error) {
	command := exec.CommandContext(ctx, "tesseract", path, "stdout", "-l", tesseractLanguages, "--psm", "4")
	var output limitedOutput
	command.Stdout = &output
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("receipt OCR timed out")
		}
		if output.overflow {
			return "", fmt.Errorf("OCR output was too large; use a clearer receipt image")
		}
		return "", fmt.Errorf("receipt OCR failed: %w", err)
	}
	return output.String(), nil
}

// normalizeOCRText repairs systematic multi-language Tesseract artifacts:
// CJK characters separated by spaces, circled digits read for plain digits,
// and a backslash read for the yen sign.
func normalizeOCRText(text string) string {
	text = strings.NewReplacer("\\", "¥", "①", "1", "②", "2", "③", "3", "④", "4", "⑤", "5", "⑥", "6", "⑦", "7", "⑧", "8", "⑨", "9", "⑩", "10", "⑪", "11", "⑫", "12").Replace(text)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		runes := []rune(line)
		var out []rune
		for j, r := range runes {
			if r == ' ' && j > 0 && j+1 < len(runes) && isCJK(runes[j-1]) && isCJK(runes[j+1]) {
				continue
			}
			out = append(out, r)
		}
		lines[i] = string(out)
	}
	return strings.Join(lines, "\n")
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || r == 'ー' || r == '〒'
}

func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

var (
	// pricePattern matches a price at the end of a line: an optional currency
	// symbol, a grouped or plain number, an optional fraction, an optional
	// currency word, and an optional tax marker such as * or ※.
	pricePattern = regexp.MustCompile(`(?i)(-\s*)?[$€£¥￥]?\s*(\d{1,3}(?:[,.]\d{3})+(?:[.,]\d{1,3})?|\d+(?:[.,]\d{1,3})?)\s*(?:円|元|USD|EUR|GBP|JPY|CNY)?\s*(?:[*※#]|\(?[A-Z]\)?)?\s*$`)

	// Lines that identify the store or receipt rather than a purchase.
	headerPattern = regexp.MustCompile(`(?i)(\btel\b|\bphone\b|\bfax\b|\breceipt\b|\binvoice\b|\border\s*(?:no|#)|\bno\.|#\s*\d|\bcashier\b|\bregister\b|\bserver\b|\bwww\.|https?:|@|\baddress\b|電話|ＴＥＬ|住所|〒|伝票|レシート|領収|レジ|担当|登録番号|単号|单号|發票|发票|地址|电话|電話|收银|收銀|店番|会員)`)

	// Subtotal, tax, payment, change, points, and discount lines.
	nonItemPattern = regexp.MustCompile(`(?i)(\b(?:sub-?total|total|tax|vat|gst|tip|cash|card|visa|master\s?card|amex|change|balance|amount\s+due|paid|payment|tender(?:ed)?|points?|discount|coupon|rounding|due)\b|小計|合計|総計|税|内税|外税|対象|お釣|釣銭|現計|預り|預かり|お預|現金|クレジット|支払|ポイント|割引|値引|小计|合计|总计|總計|找零|找補|现金|实付|實付|应付|應付|总额|總額|稅|支付|微信|支付宝|刷卡|折扣|优惠|優惠|积分|積分)`)

	totalPattern    = regexp.MustCompile(`(?i)(\btotal\b|amount\s+due|balance\s+due|合計|総計|合计|总计|總計|总额|總額|应付|應付|实付|實付|お支払|お会計)`)
	subtotalPattern = regexp.MustCompile(`(?i)(sub-?total|小計|小计)`)
	taxPattern      = regexp.MustCompile(`(?i)(\btax\b|\bvat\b|\bgst\b|税|稅)`)

	phonePattern = regexp.MustCompile(`\d{2,4}\s*[-‐ー−)）]\s*\d{2,4}\s*[-‐ー−]\s*\d{3,4}|\+\d[\d\s-]{7,}`)
	datePattern  = regexp.MustCompile(`\d{4}\s*[-/.年]\s*\d{1,2}\s*[-/.月]\s*\d{1,2}|\d{1,2}\s*[-/.]\s*\d{1,2}\s*[-/.]\s*\d{2,4}|\d{1,2}\s*:\s*\d{2}`)
	longDigits   = regexp.MustCompile(`\d{8,}`)
)

type priceLine struct {
	index       int
	description string
	amount      int64
	line        string
}

// priceOf returns the price at the end of line (minor units) and the text
// before it. Money without a currency symbol must carry a decimal part in
// currencies that have fraction digits, which keeps street numbers out.
func priceOf(line string, digits int) (description string, amount int64, ok bool) {
	match := pricePattern.FindStringSubmatchIndex(line)
	if match == nil {
		return "", 0, false
	}
	if match[2] >= 0 {
		return "", 0, false // negative: discount
	}
	number := line[match[4]:match[5]]
	hasSymbol := strings.ContainsAny(line[match[0]:match[4]], "$€£¥￥") || match[5] < len(line) && strings.ContainsAny(line[match[5]:], "円元")
	if digits > 0 && !hasSymbol && !strings.ContainsAny(number, ".,") {
		return "", 0, false
	}
	amount, ok = ParseAmount(number, digits)
	if !ok {
		return "", 0, false
	}
	description = strings.TrimSpace(strings.TrimRight(line[:match[0]], " \t:：-–—·.…_$€£¥￥"))
	return description, amount, true
}

// anyPrice returns the last price on a line, used for total/subtotal/tax lines.
func anyPrice(line string, digits int) (int64, bool) {
	_, amount, ok := priceOf(line, digits)
	return amount, ok
}

func looksLikeItemText(description string) bool {
	letters, other := 0, 0
	for _, r := range description {
		switch {
		case unicode.IsLetter(r):
			letters++
		case unicode.IsSpace(r):
		default:
			other++
		}
	}
	return letters >= 1 && letters >= other
}

// parseReceiptText extracts item candidates and the grand total from raw OCR
// text. Header, tax, payment, and date/phone/ID lines are skipped, items stop
// at the total line, and when item sums can be reconciled with the printed
// totals the leading junk is trimmed to make them match.
func parseReceiptText(text string, digits int) ([]ItemSuggestion, int64) {
	lines := strings.Split(text, "\n")
	var total int64
	totalIndex := -1
	var targets []int64
	var taxes []int64
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || headerPattern.MatchString(line) {
			continue
		}
		amount, ok := anyPrice(line, digits)
		if !ok {
			continue
		}
		switch {
		case subtotalPattern.MatchString(line):
			targets = append(targets, amount)
		case totalPattern.MatchString(line) && !taxPattern.MatchString(line):
			total, totalIndex = amount, i
		case taxPattern.MatchString(line):
			taxes = append(taxes, amount)
		}
	}
	if total > 0 {
		targets = append(targets, total)
		for _, tax := range taxes {
			if total > tax {
				targets = append(targets, total-tax)
			}
		}
	}

	var candidates []priceLine
	for i, raw := range lines {
		if totalIndex >= 0 && i >= totalIndex {
			break
		}
		line := strings.TrimSpace(raw)
		if line == "" || headerPattern.MatchString(line) || nonItemPattern.MatchString(line) ||
			phonePattern.MatchString(line) || datePattern.MatchString(line) || longDigits.MatchString(line) {
			continue
		}
		description, amount, ok := priceOf(line, digits)
		if !ok || !looksLikeItemText(description) {
			continue
		}
		candidates = append(candidates, priceLine{index: i, description: description, amount: amount, line: line})
	}

	for start := range candidates {
		var sum int64
		for _, candidate := range candidates[start:] {
			sum += candidate.amount
		}
		for _, target := range targets {
			if sum == target {
				candidates = candidates[start:]
				goto done
			}
		}
	}
done:
	items := make([]ItemSuggestion, len(candidates))
	for i, candidate := range candidates {
		items[i] = ItemSuggestion{Description: candidate.description, AmountMinor: candidate.amount}
	}
	return items, total
}
