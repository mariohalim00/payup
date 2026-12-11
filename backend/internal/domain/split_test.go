package domain

import "testing"

func TestAllocatePercentageSplitConservesCents(t *testing.T) {
	shares, err := AllocateSplit(101, "percentage", []string{"a", "b"}, nil, []int64{5000, 5000}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if shares[0].MinorUnits != 51 || shares[1].MinorUnits != 50 {
		t.Fatalf("shares = %#v, want 51/50 minor units", shares)
	}
}

func TestAllocateExactSplitRequiresExactTotal(t *testing.T) {
	_, err := AllocateSplit(1000, "exact", []string{"a", "b"}, []int64{400, 500}, nil, nil)
	if err == nil {
		t.Fatal("expected an error when exact shares do not equal the expense total")
	}
}

func TestAllocateItemSplitSumsPerItemShares(t *testing.T) {
	shares, err := AllocateSplit(1001, "items", []string{"a", "b", "c"}, nil, nil, []ItemAllocation{
		{MinorUnits: 501, MemberIDs: []string{"a", "b"}},
		{MinorUnits: 500, MemberIDs: []string{"c"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{251, 250, 500}
	for i, share := range shares {
		if share.MinorUnits != want[i] {
			t.Fatalf("share %q = %d, want %d", share.MemberID, share.MinorUnits, want[i])
		}
	}
}

func TestAllocateSplitRejectsDuplicateParticipants(t *testing.T) {
	_, err := AllocateSplit(100, "equal", []string{"a", "a"}, nil, nil, nil)
	if err == nil {
		t.Fatal("expected an error for a duplicate participant")
	}
}
