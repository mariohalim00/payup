package domain

import (
	"fmt"
	"sort"
)

type ItemAllocation struct {
	Description string   `json:"description,omitempty"`
	MinorUnits  int64    `json:"minorUnits"`
	MemberIDs   []string `json:"memberIds"`
}

func AllocateSplit(total int64, method string, memberIDs []string, exact, percentages []int64, items []ItemAllocation) ([]Share, error) {
	if total <= 0 || len(memberIDs) == 0 {
		return nil, fmt.Errorf("a positive total and at least one participant are required")
	}

	indexByID := make(map[string]int, len(memberIDs))
	shares := make([]Share, len(memberIDs))
	for i, memberID := range memberIDs {
		if memberID == "" {
			return nil, fmt.Errorf("participant ID cannot be empty")
		}
		if _, exists := indexByID[memberID]; exists {
			return nil, fmt.Errorf("participant %q is duplicated", memberID)
		}
		indexByID[memberID] = i
		shares[i].MemberID = memberID
	}

	switch method {
	case "equal":
		equal, _ := EqualSplit(total, memberIDs)
		return equal, nil
	case "exact":
		if len(exact) != len(memberIDs) {
			return nil, fmt.Errorf("exact shares must match participants")
		}
		var sum int64
		for i, amount := range exact {
			if amount < 0 || sum > total-amount {
				return nil, fmt.Errorf("exact shares must be non-negative and sum to the expense total")
			}
			sum += amount
			shares[i].MinorUnits = amount
		}
		if sum != total {
			return nil, fmt.Errorf("exact shares must sum to the expense total")
		}
		return shares, nil
	case "percentage":
		if len(percentages) != len(memberIDs) {
			return nil, fmt.Errorf("percentages must match participants")
		}
		var percentageTotal int64
		type fraction struct {
			index int
			value int64
		}
		fractions := make([]fraction, len(percentages))
		var allocated int64
		for i, percentage := range percentages {
			if percentage < 0 || percentageTotal > 10000-percentage {
				return nil, fmt.Errorf("percentages must be between 0 and 100 and sum to 100")
			}
			percentageTotal += percentage
			whole := (total / 10000) * percentage
			remainder := (total % 10000) * percentage
			shares[i].MinorUnits = whole + remainder/10000
			fractions[i] = fraction{index: i, value: remainder % 10000}
			allocated += shares[i].MinorUnits
		}
		if percentageTotal != 10000 {
			return nil, fmt.Errorf("percentages must sum to 100")
		}
		sort.SliceStable(fractions, func(i, j int) bool {
			return fractions[i].value > fractions[j].value
		})
		for i := int64(0); i < total-allocated; i++ {
			shares[fractions[i].index].MinorUnits++
		}
		return shares, nil
	case "items":
		if len(items) == 0 {
			return nil, fmt.Errorf("at least one item allocation is required")
		}
		var itemTotal int64
		for _, item := range items {
			if item.MinorUnits < 0 || len(item.MemberIDs) == 0 || itemTotal > total-item.MinorUnits {
				return nil, fmt.Errorf("item allocations must be non-negative and sum to the expense total")
			}
			itemTotal += item.MinorUnits
			seen := make(map[string]struct{}, len(item.MemberIDs))
			for itemIndex, memberID := range item.MemberIDs {
				index, exists := indexByID[memberID]
				if !exists {
					return nil, fmt.Errorf("item assigned to a non-participant")
				}
				if _, exists := seen[memberID]; exists {
					return nil, fmt.Errorf("item participant %q is duplicated", memberID)
				}
				seen[memberID] = struct{}{}
				shares[index].MinorUnits += item.MinorUnits / int64(len(item.MemberIDs))
				if int64(itemIndex) < item.MinorUnits%int64(len(item.MemberIDs)) {
					shares[index].MinorUnits++
				}
			}
		}
		if itemTotal != total {
			return nil, fmt.Errorf("item allocations must sum to the expense total")
		}
		return shares, nil
	default:
		return nil, fmt.Errorf("unsupported split method %q", method)
	}
}
