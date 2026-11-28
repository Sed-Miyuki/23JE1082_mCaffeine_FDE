package pdf

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"pep-po-tool/internal/domain"
)

func TestParseMoneyPaise(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"₹1,24,500.00", 12450000},
		{"Rs. 124500", 12450000},
		{"INR 1,24,500", 12450000},
		{"124,500", 12450000},
		{"₹245.50", 24550},
		{"Rs 95.5", 9550},
	}

	for _, tc := range cases {
		got, err := ParseMoneyPaise(tc.in)
		if err != nil {
			t.Fatalf("ParseMoneyPaise(%q) unexpected err: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseMoneyPaise(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}

	if _, err := ParseMoneyPaise("-100"); err == nil {
		t.Fatal("expected error for negative money")
	}
}

func TestParsePODate(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"15-11-2026", "2026-11-15"},
		{"15/11/2026", "2026-11-15"},
		{"15.11.2026", "2026-11-15"},
		{"15 Nov 2026", "2026-11-15"},
		{"2026-11-15", "2026-11-15"},
	}

	for _, tc := range cases {
		got, err := ParsePODate(tc.in)
		if err != nil {
			t.Fatalf("ParsePODate(%q) unexpected err: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParsePODate(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCheckReadability_DetectsGarbledAndScans(t *testing.T) {
	if ok, _ := CheckReadability("   \n\t  short  "); ok {
		t.Fatal("expected short/empty text to be flagged unreadable")
	}

	garbled := `×¸÷ ¿«°×¦¶ U«¿¦®¸÷¿°§¯ ×C±¿§¨°¤¤¦ ¶÷¯°·¨¨¸ «¬¬Y¶
·A÷¤¶T¨© ¯±¶§® ´¸÷ ÷¶©®®«×¶T¦¦ ¯¶»«C »§¬§ ¸¦´©©K¿©¤´
¦§°§×¦X© ±»NA÷ ¶¤§¨ N¶W¸×¿§®`
	if ok, _ := CheckReadability(garbled); ok {
		t.Fatal("expected garbled text to be flagged unreadable")
	}
}

func TestSamplePDFsEndToEnd(t *testing.T) {
	root := filepath.Join("..", "..")
	sample1 := filepath.Join(root, "sample_1_digital.pdf")
	if _, err := os.Stat(sample1); os.IsNotExist(err) {
		t.Skip("sample PDFs not present in working directory")
	}

	ctx := context.Background()

	// 1. sample_1_digital.pdf: clean digital PO, 5 items including wrapped MC-027
	b1, err := os.ReadFile(sample1)
	if err != nil {
		t.Fatal(err)
	}
	t1, err := ExtractLayoutText(ctx, b1)
	if err != nil {
		t.Fatalf("ExtractLayoutText sample_1: %v", err)
	}
	if ok, reason := CheckReadability(t1); !ok {
		t.Fatalf("expected sample_1 readable, got %q", reason)
	}
	p1 := ParseDigitalPOText(t1)
	if p1.PONumber == nil || *p1.PONumber != "PO-2026-001" {
		t.Fatalf("sample_1 PONumber = %v", p1.PONumber)
	}
	if p1.PODate == nil || *p1.PODate != "2026-11-15" {
		t.Fatalf("sample_1 PODate = %v", p1.PODate)
	}
	if p1.VendorName == nil || *p1.VendorName != "ABC Industries" {
		t.Fatalf("sample_1 VendorName = %v", p1.VendorName)
	}
	if p1.DocumentTotalPaise == nil || *p1.DocumentTotalPaise != 25420000 {
		t.Fatalf("sample_1 DocumentTotalPaise = %v", p1.DocumentTotalPaise)
	}
	if len(p1.LineItems) != 5 {
		t.Fatalf("sample_1 expected 5 line items, got %d: %+v", len(p1.LineItems), p1.LineItems)
	}
	wantDesc := "Coffee Body Scrub with Arabica Extract and Walnut Shell 250g"
	if p1.LineItems[3].SKU != "MC-027" || p1.LineItems[3].Description != wantDesc {
		t.Fatalf("sample_1 wrapped line item mismatch: %+v", p1.LineItems[3])
	}
	if p1.ExtractionMethod != domain.ExtractionTextLayer {
		t.Fatalf("expected text_layer, got %s", p1.ExtractionMethod)
	}

	// 2. sample_2_mismatch.pdf: P.O. # PO-2026-003, 20.11.2026, INR, 3 items = 1,24,500 vs printed 1,42,500
	b2, err := os.ReadFile(filepath.Join(root, "sample_2_mismatch.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	t2, err := ExtractLayoutText(ctx, b2)
	if err != nil {
		t.Fatal(err)
	}
	p2 := ParseDigitalPOText(t2)
	if p2.PONumber == nil || *p2.PONumber != "PO-2026-003" {
		t.Fatalf("sample_2 PONumber = %v", p2.PONumber)
	}
	if p2.PODate == nil || *p2.PODate != "2026-11-20" {
		t.Fatalf("sample_2 PODate = %v", p2.PODate)
	}
	if p2.VendorName == nil || *p2.VendorName != "XYZ Cosmetics LLP" {
		t.Fatalf("sample_2 VendorName = %v", p2.VendorName)
	}
	if p2.DocumentTotalPaise == nil || *p2.DocumentTotalPaise != 14250000 {
		t.Fatalf("sample_2 DocumentTotalPaise = %v", p2.DocumentTotalPaise)
	}
	if len(p2.LineItems) != 3 {
		t.Fatalf("sample_2 expected 3 line items, got %d", len(p2.LineItems))
	}

	// 3. sample_3_resent.pdf: 15 Nov 2026, PO-2026-001
	b3, err := os.ReadFile(filepath.Join(root, "sample_3_resent.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	t3, err := ExtractLayoutText(ctx, b3)
	if err != nil {
		t.Fatal(err)
	}
	p3 := ParseDigitalPOText(t3)
	if p3.PONumber == nil || *p3.PONumber != "PO-2026-001" {
		t.Fatalf("sample_3 PONumber = %v", p3.PONumber)
	}
	if p3.PODate == nil || *p3.PODate != "2026-11-15" {
		t.Fatalf("sample_3 PODate = %v", p3.PODate)
	}

	// 4. sample_4_garbled.pdf: detected as unreadable
	b4, err := os.ReadFile(filepath.Join(root, "sample_4_garbled.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	t4, err := ExtractLayoutText(ctx, b4)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := CheckReadability(t4); ok {
		t.Fatal("expected sample_4_garbled.pdf to be rejected as unreadable")
	}
}
