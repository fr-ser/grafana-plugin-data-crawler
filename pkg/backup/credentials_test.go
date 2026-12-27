package backup

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"grafana-plugin-loader/pkg/testutils"
)

var testCredentials = DropboxCredentials{AppKey: "my-key", AppSecret: "my-secret", RefreshToken: "my-refresh-token"}

// startTokenServer imitates the token endpoint of Dropbox and stores the parameters of the last request
func startTokenServer(t *testing.T, status int, response string) (oauth2.Endpoint, *url.Values) {
	t.Helper()
	received := &url.Values{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, secret, _ := r.BasicAuth()
		if key != testCredentials.AppKey || secret != testCredentials.AppSecret {
			t.Errorf("Received the wrong app credentials: %q %q", key, secret)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("Received error: %s", err)
		}
		*received = r.PostForm

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		testutils.Write(t, w, response)
	}))
	t.Cleanup(server.Close)

	return oauth2.Endpoint{TokenURL: server.URL, AuthStyle: dropboxEndpoint.AuthStyle}, received
}

func TestDropboxCredentialsFile(t *testing.T) {
	location := t.TempDir() + "/.dropbox_token"
	// an existing file that everyone can read
	testutils.WriteFile(t, location, "old-access-token", 0644)

	if err := WriteDropboxCredentials(location, testCredentials); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	credentials, err := ReadDropboxCredentials(location)

	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if credentials != testCredentials {
		t.Errorf("Received the wrong credentials: %+v", credentials)
	}
	info, err := os.Stat(location)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("Expected that only the owner can read the file. Got: %s", info.Mode())
	}
}

func TestReadDropboxCredentialsMissingFile(t *testing.T) {
	_, err := ReadDropboxCredentials(t.TempDir() + "/.dropbox_token")

	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Expected an error about the missing file, received: %v", err)
	}
}

func TestReadDropboxCredentialsInvalidFile(t *testing.T) {
	for name, content := range map[string]string{
		"plain access token":    "sl.secret-value",
		"missing refresh token": `{"app_key": "secret-value", "app_secret": "secret-value"}`,
	} {
		t.Run(name, func(t *testing.T) {
			location := t.TempDir() + "/.dropbox_token"
			testutils.WriteFile(t, location, content, 0600)

			_, err := ReadDropboxCredentials(location)

			if err == nil || !strings.Contains(err.Error(), "make dropbox-login") {
				t.Fatalf("Expected an error with the solution, received: %v", err)
			}
			if strings.Contains(err.Error(), "secret-value") {
				t.Errorf("The error contains a secret: %v", err)
			}
		})
	}
}

func TestDropboxLoginURL(t *testing.T) {
	loginURL, err := url.Parse(DropboxLoginURL("my-key"))
	if err != nil {
		t.Fatal(err)
	}

	expected := url.Values{"client_id": {"my-key"}, "response_type": {"code"}, "token_access_type": {"offline"}}
	if loginURL.Query().Encode() != expected.Encode() {
		t.Errorf("Expected the parameters %v. Got: %v", expected, loginURL.Query())
	}
}

func TestRequestCredentials(t *testing.T) {
	endpoint, received := startTokenServer(t, http.StatusOK,
		`{"access_token": "my-access-token", "expires_in": 14400, "refresh_token": "my-refresh-token"}`)

	credentials, err := requestCredentials(endpoint, "my-key", "my-secret", "my-code")

	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if credentials != testCredentials {
		t.Errorf("Received the wrong credentials: %+v", credentials)
	}
	if received.Get("grant_type") != "authorization_code" || received.Get("code") != "my-code" {
		t.Errorf("Received the wrong parameters: %v", received)
	}
}

func TestRequestCredentialsWithoutRefreshToken(t *testing.T) {
	endpoint, _ := startTokenServer(t, http.StatusOK, `{"access_token": "my-access-token", "expires_in": 14400}`)

	if _, err := requestCredentials(endpoint, "my-key", "my-secret", "my-code"); err == nil {
		t.Error("Expected an error about the missing refresh token")
	}
}
