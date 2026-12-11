package domain

import (
	"fmt"
	"sort"

	"golang.org/x/text/currency"
)

// newerCurrencies are active ISO 4217 codes that the bundled CLDR data in
// golang.org/x/text predates, with their minor-unit digits.
var newerCurrencies = map[string]int{"MRU": 2, "SLE": 2, "VES": 2, "XCG": 2, "ZWG": 2}

// CurrencyDigits returns the number of minor-unit fraction digits for an
// ISO 4217 code, using CLDR data (the same source browsers use for Intl).
func CurrencyDigits(code string) (int, error) {
	if digits, ok := newerCurrencies[code]; ok {
		return digits, nil
	}
	unit, err := currency.ParseISO(code)
	if err != nil {
		return 0, fmt.Errorf("unrecognized currency %q", code)
	}
	scale, _ := currency.Standard.Rounding(unit)
	return scale, nil
}

type Share struct {
	MemberID   string `json:"memberId"`
	MinorUnits int64  `json:"minorUnits"`
}

type Transfer struct {
	From       string `json:"from"`
	To         string `json:"to"`
	MinorUnits int64  `json:"minorUnits"`
}

func EqualSplit(totalMinor int64, memberIDs []string) ([]Share, int64) {
	if len(memberIDs) == 0 {
		return nil, totalMinor
	}

	base := totalMinor / int64(len(memberIDs))
	remainder := totalMinor % int64(len(memberIDs))
	shares := make([]Share, len(memberIDs))
	for i, memberID := range memberIDs {
		amount := base
		if int64(i) < remainder {
			amount++
		}
		shares[i] = Share{MemberID: memberID, MinorUnits: amount}
	}
	return shares, totalMinor - base*int64(len(memberIDs)) - remainder
}

func ReimbursementPlan(balances map[string]int64) []Transfer {
	type balance struct {
		memberID string
		amount   int64
	}

	creditors := make([]balance, 0)
	debtors := make([]balance, 0)
	for memberID, amount := range balances {
		if amount > 0 {
			creditors = append(creditors, balance{memberID: memberID, amount: amount})
		} else if amount < 0 {
			debtors = append(debtors, balance{memberID: memberID, amount: -amount})
		}
	}
	sort.Slice(creditors, func(i, j int) bool { return creditors[i].amount > creditors[j].amount })
	sort.Slice(debtors, func(i, j int) bool { return debtors[i].amount > debtors[j].amount })

	plan := make([]Transfer, 0)
	for ci, di := 0, 0; ci < len(creditors) && di < len(debtors); {
		amount := creditors[ci].amount
		if debtors[di].amount < amount {
			amount = debtors[di].amount
		}
		plan = append(plan, Transfer{
			From:       debtors[di].memberID,
			To:         creditors[ci].memberID,
			MinorUnits: amount,
		})

		creditors[ci].amount -= amount
		debtors[di].amount -= amount
		if creditors[ci].amount == 0 {
			ci++
		}
		if debtors[di].amount == 0 {
			di++
		}
	}
	return plan
}
