package receipt

import "testing"

func TestAmountCandidateUsesLastCurrencyAmountAndThousandsSeparators(t *testing.T) {
	amount, ok := amountCandidate("Coffee 4.50\nSubtotal 1,004.50\nTotal $1,204.75", "USD")
	if !ok || amount != 120475 {
		t.Fatalf("amountCandidate() = (%d, %t), want (120475, true)", amount, ok)
	}
}

func TestAmountCandidateLeavesAmbiguousTextUnpriced(t *testing.T) {
	if amount, ok := amountCandidate("Total 12,50", "USD"); ok || amount != 0 {
		t.Fatalf("amountCandidate() = (%d, %t), want (0, false)", amount, ok)
	}
}

func TestAmountCandidateParsesZeroAndThreeFractionCurrencies(t *testing.T) {
	tests := []struct {
		text     string
		currency string
		want     int64
	}{
		{text: "合計 ¥1,234", currency: "JPY", want: 1234},
		{text: "Total 12.345", currency: "KWD", want: 12345},
		{text: "总计 ¥26.50", currency: "CNY", want: 2650},
	}
	for _, test := range tests {
		amount, ok := amountCandidate(test.text, test.currency)
		if !ok || amount != test.want {
			t.Errorf("amountCandidate(%q, %q) = (%d, %t), want (%d, true)", test.text, test.currency, amount, ok, test.want)
		}
	}
}

func TestItemSuggestionsExtractJapaneseReceiptItems(t *testing.T) {
	items := itemSuggestions("お茶 ¥500\nケーキ ¥800\n合計 ¥1,300", "JPY")
	if len(items) != 2 {
		t.Fatalf("itemSuggestions() returned %d items, want 2", len(items))
	}
	if items[0] != (ItemSuggestion{Description: "お茶", AmountMinor: 500}) {
		t.Errorf("first item = %#v", items[0])
	}
	if items[1] != (ItemSuggestion{Description: "ケーキ", AmountMinor: 800}) {
		t.Errorf("second item = %#v", items[1])
	}
}

func TestLanguageForAllowsOnlySupportedReceiptLanguages(t *testing.T) {
	tests := map[string]string{
		"":        "eng",
		"en":      "eng",
		"ja":      "eng+jpn",
		"zh-Hans": "eng+chi_sim",
		"zh-Hant": "eng+chi_tra",
	}
	for input, want := range tests {
		got, err := languageFor(input)
		if err != nil || got != want {
			t.Errorf("languageFor(%q) = (%q, %v), want (%q, nil)", input, got, err, want)
		}
	}
	if _, err := languageFor("eng;rm"); err == nil {
		t.Fatal("languageFor accepted an unsupported language value")
	}
}
