package domain

import "testing"

func TestEqualSplitConservesMinorUnits(t *testing.T) {
	shares, remainder := EqualSplit(1001, []string{"A", "B", "C"})
	if remainder != 0 {
		t.Fatalf("remainder = %d, want 0", remainder)
	}

	var total int64
	for _, share := range shares {
		total += share.MinorUnits
	}
	if total != 1001 {
		t.Fatalf("allocated total = %d, want 1001", total)
	}
	if got := shares[0].MinorUnits; got != 334 {
		t.Fatalf("first share = %d, want 334", got)
	}
}

func TestReimbursementPlanOffsetsBalances(t *testing.T) {
	plan := ReimbursementPlan(map[string]int64{
		"A": 600,
		"B": -250,
		"C": -350,
	})
	if len(plan) != 2 {
		t.Fatalf("transfer count = %d, want 2", len(plan))
	}

	remaining := map[string]int64{"A": 600, "B": -250, "C": -350}
	for _, transfer := range plan {
		remaining[transfer.From] += transfer.MinorUnits
		remaining[transfer.To] -= transfer.MinorUnits
	}
	for member, balance := range remaining {
		if balance != 0 {
			t.Fatalf("%s balance = %d, want 0", member, balance)
		}
	}
}

func TestCurrencyDigits(t *testing.T) {
	for code, want := range map[string]int{"JPY": 0, "USD": 2, "KWD": 3, "EUR": 2} {
		got, err := CurrencyDigits(code)
		if err != nil || got != want {
			t.Errorf("CurrencyDigits(%s) = %d, %v; want %d", code, got, err, want)
		}
	}
	if _, err := CurrencyDigits("ZZZZ"); err == nil {
		t.Error("expected error for invalid code")
	}
}
