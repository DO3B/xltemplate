// Package utils provides shared helper utilities for xltemplate.
package utils

import (
	"log/slog"
	"strings"
)

// NoValueScan logs a warning for each line in result that contains "<no value>".
func NoValueScan(result string) {
	lineIndex := 1

	for line := range strings.SplitSeq(result, "\n") {
		if strings.Contains(line, "<no value>") {
			slog.Warn("<no value> detected", "line", lineIndex, "text", line)
		}

		lineIndex++
	}
}
