package db

import (
	"fmt"
	"strings"
)

// NormalizeScanProfile caps execution time at admission, including direct DB
// creation paths. Empty mode preserves existing task behavior.
func NormalizeScanProfile(mode string, seconds int) (string, int, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	limit := 0
	switch mode {
	case "":
		return "", seconds, nil
	case "quick":
		limit = 600
	case "standard":
		limit = 3600
	case "deep":
		limit = 14400
	default:
		return "", 0, fmt.Errorf("scan_mode must be quick, standard or deep")
	}
	if seconds <= 0 || seconds > limit {
		seconds = limit
	}
	return mode, seconds, nil
}
