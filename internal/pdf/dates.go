package pdf

import (
	"fmt"
	"strings"
	"time"
)

var supportedDateLayouts = []string{
	"02-01-2006",
	"2-1-2006",
	"02/01/2006",
	"2/1/2006",
	"02.01.2006",
	"2.1.2006",
	"02 Jan 2006",
	"2 Jan 2006",
	"02 January 2006",
	"2 January 2006",
	"2006-01-02",
}

// ParsePODate parses D-M-Y and ISO date strings into canonical ISO YYYY-MM-DD.
func ParsePODate(raw string) (string, error) {
	cleaned := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if cleaned == "" {
		return "", fmt.Errorf("empty date string")
	}

	for _, layout := range supportedDateLayouts {
		if t, err := time.Parse(layout, cleaned); err == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("unsupported date format %q", raw)
}
