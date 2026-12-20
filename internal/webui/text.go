package webui

import (
	"strings"

	"github.com/janmz/churchtools-utilities/textnorm"
)

// PrintableLines removes control characters but keeps the line breaks.
func PrintableLines(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = textnorm.Printable(line)
	}
	return strings.Join(lines, "\n")
}
