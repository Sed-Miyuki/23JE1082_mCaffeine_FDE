package pdf

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseMoneyPaise parses Indian/standard rupee strings (e.g. "₹1,24,500.00", "Rs. 124500", "INR 1,24,500", "124,500")
// into exact integer paise without using floating-point arithmetic.
func ParseMoneyPaise(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("empty money string")
	}

	// Strip common currency prefixes/tokens case-insensitively
	s = strings.ReplaceAll(s, "₹", "")
	upper := strings.ToUpper(s)
	for _, prefix := range []string{"INR", "RS.", "RS"} {
		if strings.HasPrefix(upper, prefix) {
			s = strings.TrimSpace(s[len(prefix):])
			upper = strings.ToUpper(s)
		}
	}

	s = strings.ReplaceAll(s, ",", "")
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("invalid money string %q", raw)
	}

	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("invalid money decimal format %q", raw)
	}

	wholeStr := parts[0]
	if wholeStr == "" {
		wholeStr = "0"
	}
	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil || whole < 0 {
		return 0, fmt.Errorf("invalid whole rupees in %q", raw)
	}

	var paise int64
	if len(parts) == 2 {
		frac := parts[1]
		if len(frac) == 0 {
			paise = 0
		} else if len(frac) == 1 {
			p, err := strconv.ParseInt(frac+"0", 10, 64)
			if err != nil || p < 0 {
				return 0, fmt.Errorf("invalid fractional paise in %q", raw)
			}
			paise = p
		} else if len(frac) == 2 {
			p, err := strconv.ParseInt(frac, 10, 64)
			if err != nil || p < 0 {
				return 0, fmt.Errorf("invalid fractional paise in %q", raw)
			}
			paise = p
		} else {
			return 0, fmt.Errorf("too many decimal places in %q", raw)
		}
	}

	return whole*100 + paise, nil
}
