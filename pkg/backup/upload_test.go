package backup

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox"
	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox/files"
)

func TestUploadArgOverwritesPreviousBackup(t *testing.T) {
	uploadArg := newUploadArg()

	if uploadArg.Path != backupPath {
		t.Errorf("Expected path %s. Got: %s", backupPath, uploadArg.Path)
	}
	if uploadArg.Mode == nil || uploadArg.Mode.Tag != files.WriteModeOverwrite {
		t.Errorf("Expected write mode %q. Got: %+v", files.WriteModeOverwrite, uploadArg.Mode)
	}
}

func TestUploadDatabaseRequestsAnAccessToken(t *testing.T) {
	endpoint, received := startTokenServer(t, http.StatusOK,
		`{"access_token": "my-access-token", "token_type": "bearer", "expires_in": 14400}`)
	var authorization, uploaded string
	dropboxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, _ := io.ReadAll(r.Body)
		authorization, uploaded = r.Header.Get("Authorization"), string(content)
		_, _ = w.Write([]byte("{}"))
	}))
	defer dropboxServer.Close()
	database := t.TempDir() + "/plugin.db"
	_ = os.WriteFile(database, []byte("my-database"), 0600)

	err := uploadDatabase(database, dropbox.Config{
		Client:       testCredentials.httpClient(endpoint),
		URLGenerator: func(string, string, string) string { return dropboxServer.URL },
	})

	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if received.Get("grant_type") != "refresh_token" || received.Get("refresh_token") != "my-refresh-token" {
		t.Errorf("Received the wrong parameters: %v", received)
	}
	if authorization != "Bearer my-access-token" {
		t.Errorf("The upload did not use the new access token: %q", authorization)
	}
	if uploaded != "my-database" {
		t.Errorf("Received the wrong file: %q", uploaded)
	}
}

func TestUploadDatabaseReportsRevokedRefreshToken(t *testing.T) {
	endpoint, _ := startTokenServer(t, http.StatusBadRequest, `{"error": "invalid_grant"}`)
	database := t.TempDir() + "/plugin.db"
	_ = os.WriteFile(database, []byte("my-database"), 0600)

	err := uploadDatabase(database, dropbox.Config{Client: testCredentials.httpClient(endpoint)})

	if err == nil || !strings.Contains(err.Error(), "invalid_grant") {
		t.Errorf("Expected the error of Dropbox, received: %v", err)
	}
}
