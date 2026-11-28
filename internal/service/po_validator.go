package service

import (
	"fmt"
	"math"
	"strings"
	"time"

	"pep-po-tool/internal/domain"
)

const mathTolerancePaise int64 = 100 // ₹1.00 tolerance

// CheckResult captures computed totals, blocking validation errors, and non-blocking warnings.
type CheckResult struct {
	CalculatedTotalPaise *int64
	TotalsMatch          bool
	Errors               []domain.ValidationIssue
	Warnings             []domain.ValidationIssue
}

// EvaluatePOChecks performs all server-side required field, positive number, line math, and PO total checks.
func EvaluatePOChecks(po *domain.PurchaseOrder) CheckResult {
	res := CheckResult{
		Errors:   []domain.ValidationIssue{},
		Warnings: []domain.ValidationIssue{},
	}

	if po.PONumber == nil || strings.TrimSpace(*po.PONumber) == "" {
		res.Errors = append(res.Errors, domain.ValidationIssue{
			Field:   "po_number",
			Message: "PO number is required",
		})
	}

	if po.PODate == nil || strings.TrimSpace(*po.PODate) == "" {
		res.Errors = append(res.Errors, domain.ValidationIssue{
			Field:   "po_date",
			Message: "PO date is required",
		})
	} else if _, err := time.Parse("2006-01-02", strings.TrimSpace(*po.PODate)); err != nil {
		res.Errors = append(res.Errors, domain.ValidationIssue{
			Field:   "po_date",
			Message: "PO date must be a valid YYYY-MM-DD date",
		})
	}

	if po.VendorName == nil || strings.TrimSpace(*po.VendorName) == "" {
		res.Errors = append(res.Errors, domain.ValidationIssue{
			Field:   "vendor_name",
			Message: "Vendor name is required",
		})
	}

	if po.DocumentTotalPaise == nil || *po.DocumentTotalPaise <= 0 {
		res.Errors = append(res.Errors, domain.ValidationIssue{
			Field:   "document_total_paise",
			Message: "PO total must be greater than zero",
		})
	}

	var calcSum int64
	for i, item := range po.LineItems {
		if item.Quantity <= 0 {
			res.Errors = append(res.Errors, domain.ValidationIssue{
				Field:   fmt.Sprintf("line_items[%d].quantity", i),
				Message: fmt.Sprintf("Line %d: quantity must be positive", i+1),
			})
		}
		if item.UnitPricePaise <= 0 {
			res.Errors = append(res.Errors, domain.ValidationIssue{
				Field:   fmt.Sprintf("line_items[%d].unit_price_paise", i),
				Message: fmt.Sprintf("Line %d: unit price must be positive", i+1),
			})
		}
		expectedLine := int64(math.Round(item.Quantity * float64(item.UnitPricePaise)))
		if absInt64(expectedLine-item.LineTotalPaise) > mathTolerancePaise {
			res.Errors = append(res.Errors, domain.ValidationIssue{
				Field:   fmt.Sprintf("line_items[%d].line_total_paise", i),
				Message: fmt.Sprintf("Line %d: quantity × unit price (₹%.2f) does not match line total (₹%.2f)", i+1, float64(expectedLine)/100.0, float64(item.LineTotalPaise)/100.0),
			})
		}
		calcSum += item.LineTotalPaise
	}

	if len(po.LineItems) == 0 {
		res.Warnings = append(res.Warnings, domain.ValidationIssue{
			Field:   "line_items",
			Message: "Line items not checked",
		})
		res.TotalsMatch = false
		return res
	}

	res.CalculatedTotalPaise = &calcSum
	if po.DocumentTotalPaise != nil {
		diff := absInt64(calcSum - *po.DocumentTotalPaise)
		res.TotalsMatch = diff <= mathTolerancePaise
		if !res.TotalsMatch {
			res.Errors = append(res.Errors, domain.ValidationIssue{
				Field:   "document_total_paise",
				Message: fmt.Sprintf("PO total mismatch: line items sum to ₹%.2f but document total is ₹%.2f", float64(calcSum)/100.0, float64(*po.DocumentTotalPaise)/100.0),
			})
		}
	}

	return res
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
