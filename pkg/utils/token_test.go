package utils

import (
	"errors"
	"os"
	"testing"

	"grafana-plugin-loader/pkg/testutils"
)

func TestReadToken(t *testing.T) {
	location := t.TempDir() + "/.token"
	testutils.WriteFile(t, location, "my-token\n", 0600)

	token, err := ReadToken(location)

	if err != nil {
		t.Errorf("Received error: %s", err)
	}
	if token != "my-token" {
		t.Errorf("Received the wrong token: %q", token)
	}
}

func TestReadTokenMissingFile(t *testing.T) {
	_, err := ReadToken(t.TempDir() + "/.token")

	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Expected an error about the missing file, received: %v", err)
	}
}
