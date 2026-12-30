package db

import (
	"fmt"
	"path"
	"strings"
)

// CodeLocation is a reported source location. Exports preserve its attribution
// without treating a location alone as proof of a vulnerability.
type CodeLocation struct {
	File      string `json:"file"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line,omitempty"`
	Label     string `json:"label,omitempty"`
}

func validateCodeLocations(locations []CodeLocation) error {
	if len(locations) > 30 {
		return fmt.Errorf("at most 30 code locations allowed")
	}
	for _, loc := range locations {
		if loc.File == "" || len(loc.File) > 500 || strings.ContainsAny(loc.File, "\\:\x00\r\n") || path.IsAbs(loc.File) || path.Clean(loc.File) != loc.File || loc.File == ".." || strings.HasPrefix(loc.File, "../") || loc.StartLine < 1 || loc.EndLine < 0 || loc.EndLine > 0 && loc.EndLine < loc.StartLine || len(loc.Label) > 200 {
			return fmt.Errorf("code location must have a repository-relative file and valid line range")
		}
	}
	return nil
}
