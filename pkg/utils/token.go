package utils

import (
	"fmt"
	"os"
	"strings"
)

// ReadToken returns the content of a token file without the surrounding whitespace
func ReadToken(location string) (string, error) {
	content, err := os.ReadFile(location)
	if err != nil {
		return "", fmt.Errorf("error reading the token file: %w", err)
	}

	return strings.TrimSpace(string(content)), nil
}
