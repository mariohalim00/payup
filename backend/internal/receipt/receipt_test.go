package receipt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseAmount(t *testing.T) {
	tests := []struct {
		text   string
		digits int
		want   int64
		ok     bool
	}{
		{"1,280", 0, 1280, true},
		{"¥1,280", 0, 1280, true},
		{"￥１，２８０", 0, 1280, true},
		{"1280円", 0, 1280, true},
		{"12.50", 2, 1250, true},
		{"$1,204.75", 2, 120475, true},
		{"12,50", 2, 1250, true},
		{"1.234,50", 2, 123450, true},
		{"1,234", 2, 123400, true},
		{"12", 2, 1200, true},
		{"12.345", 3, 12345, true},
		{"1,234", 3, 1234, true},
		{"", 2, 0, false},
		{"free", 2, 0, false},
		{"0", 2, 0, false},
		{"-5.00", 2, 0, false},
		{"▲300", 0, 0, false},
		{"12.5.5.5", 2, 0, false},
		{"12.505", 2, 1250500, true}, // three digits after one separator read as thousands grouping
		{"1,234,567", 0, 1234567, true},
		{"99999999999999999999", 2, 0, false},
	}
	for _, test := range tests {
		got, ok := ParseAmount(test.text, test.digits)
		if got != test.want || ok != test.ok {
			t.Errorf("ParseAmount(%q, %d) = (%d, %t), want (%d, %t)", test.text, test.digits, got, ok, test.want, test.ok)
		}
	}
}

func TestNormalizeItemsFiltersAndCaps(t *testing.T) {
	items := []ItemSuggestion{
		{"  Coffee\n beans ", 450},
		{"", 100},
		{"   ", 100},
		{"Free sample", 0},
		{"Refund", -5},
		{strings.Repeat("あ", 500), 1},
	}
	for range 150 {
		items = append(items, ItemSuggestion{"Item", 1})
	}
	got := normalizeItems(items)
	if len(got) != maxItems {
		t.Fatalf("len = %d, want %d", len(got), maxItems)
	}
	if got[0].Description != "Coffee beans" {
		t.Errorf("description = %q", got[0].Description)
	}
	if n := len([]rune(got[1].Description)); n != maxDescriptionRunes {
		t.Errorf("long description has %d runes, want %d", n, maxDescriptionRunes)
	}
}

func TestParseVLMContentConvertsAndFilters(t *testing.T) {
	content := `{
	  "merchant": "ねこ食堂",
	  "currency": "jpy",
	  "items": [
	    {"description": "カレーライス", "quantity": 2, "amount": "¥1,600"},
	    {"description": "TEL 03-1234-5678", "amount": "not a price"},
	    {"description": "", "amount": "300"},
	    {"description": "ラムネ", "quantity": 1, "amount": 180},
	    {"description": "割引", "amount": "-50"}
	  ],
	  "total": "¥1,780"
	}`
	result, err := parseVLMContent(content, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []ItemSuggestion{{"カレーライス ×2", 1600}, {"ラムネ", 180}}
	if len(result.Items) != len(want) {
		t.Fatalf("items = %+v", result.Items)
	}
	for i := range want {
		if result.Items[i] != want[i] {
			t.Errorf("item %d = %+v, want %+v", i, result.Items[i], want[i])
		}
	}
	if result.SuggestedAmountMinor != 1780 || result.SuggestedDescription != "ねこ食堂" || result.DetectedCurrency != "JPY" || result.Engine != EngineVLM {
		t.Errorf("result = %+v", result)
	}
}

func TestParseVLMContentErrors(t *testing.T) {
	for _, content := range []string{"", "not json", `{"items": []}`, `{"items":[{"description":"x","amount":"abc"}]}`} {
		if _, err := parseVLMContent(content, 2); err == nil {
			t.Errorf("parseVLMContent(%q) succeeded, want error", content)
		}
	}
}

func TestParseVLMContentFallsBackToItemSumWithoutTotal(t *testing.T) {
	result, err := parseVLMContent(`{"merchant":"","items":[{"description":"A","amount":"1.50"},{"description":"B","amount":"2.25"}],"total":""}`, 2)
	if err != nil {
		t.Fatal(err)
	}
	if result.SuggestedAmountMinor != 375 || result.SuggestedDescription != "A" {
		t.Errorf("result = %+v", result)
	}
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func ollamaServer(t *testing.T, status int, content string, check func(map[string]any)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" || r.Method != http.MethodPost {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("bad request body: %v", err)
		}
		if check != nil {
			check(request)
		}
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]any{"message": map[string]any{"role": "assistant", "content": content}})
	}))
}

func TestExtractUsesOllama(t *testing.T) {
	canned := `{"merchant":"Corner Cafe","currency":"USD","items":[
		{"description":"Latte","quantity":1,"amount":"4.50"},
		{"description":"Receipt No. 000123","quantity":1,"amount":"abc"},
		{"description":"Bagel","quantity":2,"amount":"7.00"}],"total":"12.42"}`
	server := ollamaServer(t, http.StatusOK, canned, func(request map[string]any) {
		if request["stream"] != false || request["model"] != "test-model" {
			t.Errorf("request = %v", request)
		}
		if _, ok := request["format"].(map[string]any); !ok {
			t.Errorf("format schema missing: %v", request["format"])
		}
		messages := request["messages"].([]any)
		images := messages[0].(map[string]any)["images"].([]any)
		if len(images) != 1 || images[0].(string) == "" {
			t.Errorf("image missing from request")
		}
	})
	defer server.Close()
	extractor := &Extractor{OllamaURL: server.URL, Model: "test-model", tesseract: func(context.Context, string) (string, error) {
		t.Error("tesseract must not run when the VLM succeeds")
		return "", nil
	}}
	result, err := extractor.Extract(context.Background(), testPNG(t), "USD")
	if err != nil {
		t.Fatal(err)
	}
	if result.Engine != EngineVLM || len(result.Items) != 2 || result.Items[0] != (ItemSuggestion{"Latte", 450}) ||
		result.Items[1] != (ItemSuggestion{"Bagel ×2", 700}) || result.SuggestedAmountMinor != 1242 {
		t.Errorf("result = %+v", result)
	}
}

func TestExtractFallsBackToTesseract(t *testing.T) {
	ocr := func(context.Context, string) (string, error) {
		return "Corner Cafe\nLatte 4.50\nBagel 7.00\nTotal 11.50\n", nil
	}
	bad := ollamaServer(t, http.StatusOK, `{"items": []}`, nil)
	defer bad.Close()
	failing := ollamaServer(t, http.StatusInternalServerError, "", nil)
	defer failing.Close()
	closed := ollamaServer(t, http.StatusOK, "", nil)
	closed.Close()

	for name, url := range map[string]string{"empty output": bad.URL, "http 500": failing.URL, "unreachable": closed.URL, "not configured": ""} {
		t.Run(name, func(t *testing.T) {
			result, err := (&Extractor{OllamaURL: url, tesseract: ocr}).Extract(context.Background(), testPNG(t), "USD")
			if err != nil {
				t.Fatal(err)
			}
			if result.Engine != EngineTesseract || len(result.Items) != 2 || result.SuggestedAmountMinor != 1150 {
				t.Errorf("result = %+v", result)
			}
		})
	}
}

func TestExtractRejectsBadInput(t *testing.T) {
	ocr := func(context.Context, string) (string, error) { return "", errors.New("unused") }
	extractor := &Extractor{tesseract: ocr}
	if _, err := extractor.Extract(context.Background(), []byte("GIF89a not a png"), "USD"); err == nil {
		t.Error("non-image accepted")
	}
	if _, err := extractor.Extract(context.Background(), testPNG(t), "ZZZ"); err == nil {
		t.Error("bad currency accepted")
	}
	if _, err := extractor.Extract(context.Background(), nil, "USD"); err == nil {
		t.Error("empty image accepted")
	}
}

func TestParseReceiptText(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		digits    int
		want      []ItemSuggestion
		wantTotal int64
	}{
		{
			name: "english with numeric header lines",
			text: `CORNER CAFE
123 Main Street 4.50
Tel: (555) 123-4567
Receipt No. 0012345
2024/03/15 12:30
Latte 4.50
Blueberry Muffin 3.25
Bagel x2 7.00
Subtotal 14.75
Tax 1.18
Total 15.93
VISA ****1234 15.93
Change 0.00`,
			digits:    2,
			want:      []ItemSuggestion{{"Latte", 450}, {"Blueberry Muffin", 325}, {"Bagel x2", 700}},
			wantTotal: 1593,
		},
		{
			name: "japanese convenience store",
			text: `ファミリーマート 渋谷店
〒150-0001 東京都渋谷区神宮前1-2-3
電話 03-1234-5678
2024年03月15日 12:30
レジ 02 担当 0045
登録番号 T1234567890123
おにぎり 鮭 ¥150
お茶 ¥140
唐揚げ ¥220
小計 ¥510
内消費税 ¥37
合計 ¥510
お預り ¥1,000
お釣り ¥490`,
			digits:    0,
			want:      []ItemSuggestion{{"おにぎり 鮭", 150}, {"お茶", 140}, {"唐揚げ", 220}},
			wantTotal: 510,
		},
		{
			name: "simplified chinese",
			text: `美味小馆
电话：021-5555-8888
单号：20240315001
2024-03-15 18:45
宫保鸡丁 ¥38.00
米饭 ¥3.00
合计 ¥41.00
微信支付 ¥41.00
找零 ¥0.00`,
			digits:    2,
			want:      []ItemSuggestion{{"宫保鸡丁", 3800}, {"米饭", 300}},
			wantTotal: 4100,
		},
		{
			name: "leading junk trimmed when sums reconcile",
			text: `Cafe 24 5.00
Latte 4.50
Muffin 3.25
Total 7.75`,
			digits:    2,
			want:      []ItemSuggestion{{"Latte", 450}, {"Muffin", 325}},
			wantTotal: 775,
		},
		{
			name: "discount lines and bare street numbers are not items",
			text: `Oak Street 42
Tea 2.00
Member discount -0.50
Total 1.50`,
			digits:    2,
			want:      []ItemSuggestion{{"Tea", 200}},
			wantTotal: 150,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			items, total := parseReceiptText(test.text, test.digits)
			if total != test.wantTotal {
				t.Errorf("total = %d, want %d", total, test.wantTotal)
			}
			if len(items) != len(test.want) {
				t.Fatalf("items = %+v, want %+v", items, test.want)
			}
			for i := range items {
				if items[i] != test.want[i] {
					t.Errorf("item %d = %+v, want %+v", i, items[i], test.want[i])
				}
			}
		})
	}
}

func TestNormalizeOCRText(t *testing.T) {
	got := normalizeOCRText("お 預 り \\①.000\nおにぎり 鮭 \\①⑤0\nLatte 4.50")
	want := "お預り ¥1.000\nおにぎり鮭 ¥150\nLatte 4.50"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
