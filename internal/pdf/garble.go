package pdf

import (
	"strings"
	"unicode"
)

var expectedPOTokens = []string{
	"purchase", "order", "po", "p.o", "vendor", "supplier",
	"date", "total", "qty", "quantity", "sku", "amount", "rate", "price", "inr", "rs",
}

// CheckReadability verifies whether extracted PDF text is usable English/PO text rather than a scan or garbled font encoding.
func CheckReadability(text string) (bool, string) {
	var nonSpaceCount int
	var standardASCIIAndRupee int
	var alphaNumCount int

	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		nonSpaceCount++
		if (r >= 0x20 && r <= 0x7E) || r == '₹' || r == '–' || r == '—' {
			standardASCIIAndRupee++
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if r <= 0x7E {
				alphaNumCount++
			}
		}
	}

	if nonSpaceCount < 40 {
		return false, "This PDF appears to be a scan with no readable text layer. Please enter the PO details manually."
	}

	asciiRatio := float64(standardASCIIAndRupee) / float64(nonSpaceCount)
	if asciiRatio < 0.85 {
		return false, "This PDF has a garbled or unreadable text layer and cannot be parsed automatically. Please enter the PO details manually."
	}

	alphaRatio := float64(alphaNumCount) / float64(nonSpaceCount)
	if alphaRatio < 0.45 {
		return false, "This PDF does not contain recognizable text. Please enter the PO details manually."
	}

	lower := strings.ToLower(text)
	keywordHits := 0
	for _, kw := range expectedPOTokens {
		if strings.Contains(lower, kw) {
			keywordHits++
		}
	}
	if keywordHits < 2 {
		return false, "This PDF's text layer could not be recognized as a Purchase Order. Please enter the PO details manually."
	}

	return true, ""
}
