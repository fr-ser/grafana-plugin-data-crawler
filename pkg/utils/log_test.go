package utils

import (
	"strings"
	"testing"

	"grafana-plugin-loader/pkg/testutils"
)

func TestLogRotate(t *testing.T) {
	tmpDir := t.TempDir()
	var logMaxSizeBytes int64 = 1
	logDestination := tmpDir + "/app.log"
	testutils.WriteFile(t, logDestination, "old-file", 0644)

	err := maybeRotateFile(logDestination, logMaxSizeBytes)

	if err != nil {
		t.Errorf("Received error: %s", err)
	}

	fileContent := testutils.ReadFile(t, logDestination+".backup")
	if !strings.Contains(fileContent, "old-file") {
		t.Errorf("The newly created backup file does not have the right content")
	}
}

func TestLogRotateDeletePrevious(t *testing.T) {
	tmpDir := t.TempDir()
	var logMaxSizeBytes int64 = 1
	logDestination := tmpDir + "/app.log"
	testutils.WriteFile(t, logDestination+".backup", "previous-backup", 0644)
	testutils.WriteFile(t, logDestination, "old-log", 0644)

	err := maybeRotateFile(logDestination, logMaxSizeBytes)

	if err != nil {
		t.Errorf("Received error: %s", err)
	}

	fileContent := testutils.ReadFile(t, logDestination+".backup")
	if strings.Contains(fileContent, "previous-backup") {
		t.Errorf("The previous backup content still exists")
	}
}
