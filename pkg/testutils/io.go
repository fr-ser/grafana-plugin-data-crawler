package testutils

import (
	"io"
	"os"
	"testing"
)

// CheckError reports an error, e.g. of a deferred Close
func CheckError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("Received error: %s", err)
	}
}

// Write writes the content, e.g. as the response of a test server. It does not stop the test,
// as this is not allowed in the goroutine of a server.
func Write(t *testing.T, writer io.Writer, content string) {
	t.Helper()
	if _, err := writer.Write([]byte(content)); err != nil {
		t.Errorf("Error writing: %s", err)
	}
}

// WriteFile creates a file for a test
func WriteFile(t *testing.T, location string, content string, permissions os.FileMode) {
	t.Helper()
	if err := os.WriteFile(location, []byte(content), permissions); err != nil {
		t.Fatalf("Error creating a file: %s", err)
	}
}

// ReadFile returns the content of a file
func ReadFile(t *testing.T, location string) string {
	t.Helper()
	content, err := os.ReadFile(location)
	if err != nil {
		t.Fatalf("Error reading a file: %s", err)
	}
	return string(content)
}
