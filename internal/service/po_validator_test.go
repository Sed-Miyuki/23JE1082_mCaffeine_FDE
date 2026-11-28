package service

import (
	"testing"

	"pep-po-tool/internal/domain"
)

func strPtr(s string) *string  { return &s }
func i64Ptr(v int64) *int64    { return &v }

func TestEvaluatePOChecks_ValidWithTolerance(t *testing.T) {
	po := &domain.PurchaseOrder{
		PONumber:           strPtr("PO-2026-001"),
		PODate:             strPtr("2026-11-15"),
		VendorName:         strPtr("ABC Industries"),
		DocumentTotalPaise: i64Ptr(25420050), // +50 paise within ₹1 tolerance
		LineItems: []domain.LineItem{
			{SKU: "MC-001", Description: "Body Wash", Quantity: 500, UnitPricePaise: 12000, LineTotalPaise: 6000000},
			{SKU: "HY-118", Description: "Serum", Quantity: 400, UnitPricePaise: 48550, LineTotalPaise: 19420000},
		},
	}

	res := EvaluatePOChecks(po)
	if len(res.Errors) != 0 {
		t.Fatalf("expected 0 errors, got %+v", res.Errors)
	}
	if !res.TotalsMatch {
		t.Fatalf("expected TotalsMatch=true")
	}
	if res.CalculatedTotalPaise == nil || *res.CalculatedTotalPaise != 25420000 {
		t.Fatalf("expected calculated total 25420000, got %v", res.CalculatedTotalPaise)
	}
}

func TestEvaluatePOChecks_MismatchFlagsError(t *testing.T) {
	// Mirrors sample_2_mismatch.pdf: lines = ₹1,24,500, printed total = ₹1,42,500
	po := &domain.PurchaseOrder{
		PONumber:           strPtr("PO-2026-003"),
		PODate:             strPtr("2026-11-20"),
		VendorName:         strPtr("XYZ Cosmetics LLP"),
		DocumentTotalPaise: i64Ptr(14250000),
		LineItems: []domain.LineItem{
			{SKU: "MC-001", Description: "Body Wash 200ml", Quantity: 500, UnitPricePaise: 12000, LineTotalPaise: 6000000},
			{SKU: "MC-014", Description: "Coffee Face Scrub", Quantity: 300, UnitPricePaise: 9500, LineTotalPaise: 2850000},
			{SKU: "HY-203", Description: "Sunscreen", Quantity: 200, UnitPricePaise: 18000, LineTotalPaise: 3600000},
		},
	}

	res := EvaluatePOChecks(po)
	if res.TotalsMatch {
		t.Fatalf("expected TotalsMatch=false")
	}
	if len(res.Errors) == 0 {
		t.Fatalf("expected PO total mismatch error")
	}
}

func TestEvaluatePOChecks_NoLineItemsShowsWarning(t *testing.T) {
	po := &domain.PurchaseOrder{
		PONumber:           strPtr("PO-2026-010"),
		PODate:             strPtr("2026-11-15"),
		VendorName:         strPtr("ABC Industries"),
		DocumentTotalPaise: i64Ptr(500000),
		LineItems:          nil,
	}

	res := EvaluatePOChecks(po)
	if len(res.Errors) != 0 {
		t.Fatalf("expected 0 blocking errors, got %+v", res.Errors)
	}
	if len(res.Warnings) != 1 || res.Warnings[0].Message != "Line items not checked" {
		t.Fatalf("expected 'Line items not checked' warning, got %+v", res.Warnings)
	}
}
