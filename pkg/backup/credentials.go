package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"

	"golang.org/x/oauth2"
)

// dropboxEndpoint is not taken from the Dropbox SDK, as that still uses the URLs of the old API version 1
var dropboxEndpoint = oauth2.Endpoint{
	AuthURL:   "https://www.dropbox.com/oauth2/authorize",
	TokenURL:  "https://api.dropboxapi.com/oauth2/token",
	AuthStyle: oauth2.AuthStyleInHeader,
}

// DropboxCredentials are used to request a new access token for every backup, as access tokens
// are only valid for a few hours. The refresh token does not expire.
type DropboxCredentials struct {
	AppKey       string `json:"app_key"`
	AppSecret    string `json:"app_secret"`
	RefreshToken string `json:"refresh_token"`
}

func (c DropboxCredentials) oauthConfig(endpoint oauth2.Endpoint) *oauth2.Config {
	return &oauth2.Config{ClientID: c.AppKey, ClientSecret: c.AppSecret, Endpoint: endpoint}
}

// httpClient returns a client that requests an access token when it is needed
func (c DropboxCredentials) httpClient(endpoint oauth2.Endpoint) *http.Client {
	return c.oauthConfig(endpoint).Client(context.Background(), &oauth2.Token{RefreshToken: c.RefreshToken})
}

// ReadDropboxCredentials reads the file that WriteDropboxCredentials creates
func ReadDropboxCredentials(location string) (credentials DropboxCredentials, err error) {
	content, err := os.ReadFile(location)
	if err != nil {
		return credentials, fmt.Errorf("error reading the Dropbox credentials: %w", err)
	}

	// the cause is left out, as it can contain a part of the file
	if json.Unmarshal(content, &credentials) != nil {
		return credentials, fmt.Errorf(
			"%s is not a valid JSON file, create it with `make dropbox-login` (a plain access token is not supported)",
			location,
		)
	}
	if credentials.AppKey == "" || credentials.AppSecret == "" || credentials.RefreshToken == "" {
		return credentials, fmt.Errorf(
			"%s needs an app_key, app_secret and refresh_token, create it with `make dropbox-login`", location,
		)
	}

	return credentials, nil
}

// WriteDropboxCredentials stores the credentials in a file that only its owner can read
func WriteDropboxCredentials(location string, credentials DropboxCredentials) error {
	content, err := json.MarshalIndent(credentials, "", "  ")
	if err != nil {
		return fmt.Errorf("error encoding the Dropbox credentials: %w", err)
	}
	if err = os.WriteFile(location, append(content, '\n'), 0600); err != nil {
		return fmt.Errorf("error writing the Dropbox credentials: %w", err)
	}
	// the permissions above are only used for new files
	if err = os.Chmod(location, 0600); err != nil {
		return fmt.Errorf("error restricting the access to the Dropbox credentials: %w", err)
	}
	return nil
}

// DropboxLoginURL returns the page on which the user allows the app to access their Dropbox.
// Without a redirect URL, Dropbox shows the authorization code there to copy it.
func DropboxLoginURL(appKey string) string {
	config := DropboxCredentials{AppKey: appKey}.oauthConfig(dropboxEndpoint)
	// Dropbox only issues a refresh token for "offline"
	return config.AuthCodeURL("", oauth2.SetAuthURLParam("token_access_type", "offline"))
}

// RequestDropboxCredentials exchanges the authorization code of the login page for a refresh token
func RequestDropboxCredentials(appKey string, appSecret string, code string) (DropboxCredentials, error) {
	return requestCredentials(dropboxEndpoint, appKey, appSecret, code)
}

func requestCredentials(
	endpoint oauth2.Endpoint, appKey string, appSecret string, code string,
) (DropboxCredentials, error) {
	credentials := DropboxCredentials{AppKey: appKey, AppSecret: appSecret}

	token, err := credentials.oauthConfig(endpoint).Exchange(context.Background(), code)
	if err != nil {
		return credentials, fmt.Errorf("error requesting the refresh token: %w", err)
	}
	if token.RefreshToken == "" {
		return credentials, errors.New("the response of Dropbox contains no refresh token")
	}

	credentials.RefreshToken = token.RefreshToken
	return credentials, nil
}
