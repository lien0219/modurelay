package service

import (
	"testing"
)

func TestBillingCenterPaginationBounds(t *testing.T) {
	cases := []struct {
		page, size int
		valid      bool
		wantSize   int
	}{
		{0, 0, true, 20}, {1, 20, true, 20}, {2, 101, true, 100}, {-1, 20, false, 0}, {1001, 20, true, 20},
		{1, -2, false, 0}, {int(^uint(0) >> 1), 20, false, 0},
	}
	for _, tc := range cases {
		_, size, err := NormalizeBillingCenterPage(tc.page, tc.size)
		if (err == nil) != tc.valid || (tc.valid && size != tc.wantSize) {
			t.Errorf("page=%d size=%d got %d err=%v", tc.page, tc.size, size, err)
		}
	}
}
func TestBillingReviewRequiresEvidenceAndDoesNotExceedLoss(t *testing.T) {
	cases := []struct {
		in    OpsBillingReviewInput
		valid bool
	}{
		{OpsBillingReviewInput{State: "needs_review", Note: "Needs further verification"}, true},
		{OpsBillingReviewInput{State: "confirmed_loss", Note: "Evidence cross-checked", EvidenceRef: "receipt-123", ConfirmedLossUSD: "1.50000000", RecoveredUSD: "1.25000000"}, true},
		{OpsBillingReviewInput{State: "confirmed_loss", Note: "Evidence cross-checked", ConfirmedLossUSD: "1"}, false},
		{OpsBillingReviewInput{State: "confirmed_loss", Note: "Evidence cross-checked", EvidenceRef: "receipt-123", ConfirmedLossUSD: "1", RecoveredUSD: "2"}, false},
		{OpsBillingReviewInput{State: "precision_variance", Note: "Precision only here", ConfirmedLossUSD: "0.1"}, false},
		{OpsBillingReviewInput{State: "confirmed_loss", Note: "Evidence cross-checked", EvidenceRef: "receipt-123", ConfirmedLossUSD: "1.123456789"}, false},
		{OpsBillingReviewInput{State: "confirmed_loss", Note: "Evidence cross-checked", EvidenceRef: "https://x?a=b", ConfirmedLossUSD: "1"}, false},
	}
	for _, tc := range cases {
		err := ValidateBillingReview(&tc.in)
		if (err == nil) != tc.valid {
			t.Errorf("state=%q valid=%v err=%v", tc.in.State, tc.valid, err)
		}
	}
}
