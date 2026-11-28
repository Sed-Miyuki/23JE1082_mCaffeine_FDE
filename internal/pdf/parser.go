package pdf

import (
	"regexp"
	"strconv"
	"strings"

	"pep-po-tool/internal/domain"
)

// ParsedPO holds fields extracted from a digital PO PDF text layer.
type ParsedPO struct {
	PONumber           *string
	PODate             *string
	VendorName         *string
	DocumentTotalPaise *int64
	LineItems          []domain.LineItem
	ExtractionMethod   domain.ExtractionMethod
	ExtractionWarning  string
}

var (
	rePONumber = regexp.MustCompile(`(?im)(?:P\.?\s*O\.?\s*(?:Number|No\.?|#)|Purchase\s+Order\s*(?:Number|No\.?|#)|Order\s*(?:Number|No\.?|#))\s*[:\-]?\s*([A-Z0-9][A-Z0-9\-\/]+)`)
	rePODate   = regexp.MustCompile(`(?im)(?:P\.?\s*O\.?\s*Date|Order\s*Date)\s*[:\-]?\s*(\d{1,2}[.\-\/]\d{1,2}[.\-\/]\d{4}|\d{1,2}\s+[A-Za-z]{3,9}\s+\d{4}|\d{4}-\d{2}-\d{2})`)
	reVendor   = regexp.MustCompile(`(?im)^\s*(?:Vendor|Supplier)\s*[:\-]\s*(.+)$`)
	rePOTotal  = regexp.MustCompile(`(?im)(?:PO\s+TOTAL|Grand\s+Total|Total\s+Amount)\s*[:\-]?\s*((?:₹|INR|Rs\.?)?\s*[\d,]+(?:\.\d{1,2})?)`)
	reMultiSp  = regexp.MustCompile(`\s{2,}`)
	reLineRow  = regexp.MustCompile(`^\s*(?:\d+\s{2,})?([A-Z0-9][A-Z0-9\-\/]{1,24})\s{2,}(.+?)\s{2,}([\d,]+(?:\.\d+)?)\s{2,}((?:₹|INR|Rs\.?)?\s*[\d,]+(?:\.\d{1,2})?)\s{2,}((?:₹|INR|Rs\.?)?\s*[\d,]+(?:\.\d{1,2})?)\s*$`)
	reTableHdr = regexp.MustCompile(`(?i)\b(sku|item\s*code)\b.*\bqty\b.*\b(amount|total)\b`)
	reTableEnd = regexp.MustCompile(`(?i)^\s*(po\s+total|grand\s+total|total\s+amount|terms\s*:|notes\s*:|authorised\s+signatory|amount\s+in\s+words)`)
)

// ParseDigitalPOText parses header fields, document total, and line items from readable layout-preserved text.
func ParseDigitalPOText(text string) ParsedPO {
	out := ParsedPO{
		ExtractionMethod: domain.ExtractionTextLayer,
		LineItems:        []domain.LineItem{},
	}

	if m := rePONumber.FindStringSubmatch(text); len(m) == 2 {
		v := strings.TrimSpace(m[1])
		out.PONumber = &v
	}

	if m := rePODate.FindStringSubmatch(text); len(m) == 2 {
		if iso, err := ParsePODate(m[1]); err == nil {
			out.PODate = &iso
		}
	}

	if m := reVendor.FindStringSubmatch(text); len(m) == 2 {
		rawVendor := strings.TrimSpace(m[1])
		// Strip right-hand columns (e.g. "Delivery : Bhiwandi Warehouse") separated by 2+ spaces
		parts := reMultiSp.Split(rawVendor, 2)
		v := strings.TrimSpace(parts[0])
		if v != "" {
			out.VendorName = &v
		}
	}

	if m := rePOTotal.FindStringSubmatch(text); len(m) == 2 {
		if paise, err := ParseMoneyPaise(m[1]); err == nil {
			out.DocumentTotalPaise = &paise
		}
	}

	out.LineItems = parseLineItems(text)
	return out
}

func parseLineItems(text string) []domain.LineItem {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	inTable := false
	var items []domain.LineItem

	for _, line := range lines {
		if !inTable {
			if reTableHdr.MatchString(line) {
				inTable = true
			}
			continue
		}

		if reTableEnd.MatchString(line) {
			break
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if m := reLineRow.FindStringSubmatch(line); len(m) == 6 {
			sku := strings.TrimSpace(m[1])
			desc := strings.TrimSpace(m[2])
			qtyStr := strings.ReplaceAll(strings.TrimSpace(m[3]), ",", "")
			qty, qErr := strconv.ParseFloat(qtyStr, 64)
			unitPaise, uErr := ParseMoneyPaise(m[4])
			linePaise, lErr := ParseMoneyPaise(m[5])

			if qErr == nil && uErr == nil && lErr == nil {
				items = append(items, domain.LineItem{
					LineOrder:      len(items) + 1,
					SKU:            sku,
					Description:    desc,
					Quantity:       qty,
					UnitPricePaise: unitPaise,
					LineTotalPaise: linePaise,
				})
				continue
			}
		}

		// Handle wrapped description lines (e.g., "and Walnut Shell 250g" below MC-027)
		if len(items) > 0 && !looksLikeColumnHeaderOrSeparator(trimmed) {
			items[len(items)-1].Description = strings.TrimSpace(items[len(items)-1].Description + " " + trimmed)
		}
	}

	if items == nil {
		return []domain.LineItem{}
	}
	return items
}

func looksLikeColumnHeaderOrSeparator(s string) bool {
	if strings.Trim(s, "-=_| ") == "" {
		return true
	}
	return reTableHdr.MatchString(s)
}
