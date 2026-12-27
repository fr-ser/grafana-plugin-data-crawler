package backup

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox"
	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox/files"
)

// backupPath is the location of the backup inside the Dropbox app folder
const backupPath = "/backup/plugin.db"

// newUploadArg returns the upload settings for the backup.
// The default write mode ("add") refuses to replace an existing file with different content,
// so every upload after the first would fail. "overwrite" replaces the previous backup.
func newUploadArg() *files.UploadArg {
	uploadArg := files.NewUploadArg(backupPath)
	uploadArg.Mode = &files.WriteMode{Tagged: dropbox.Tagged{Tag: files.WriteModeOverwrite}}
	return uploadArg
}

// UploadDatabase uploads the provided database to Dropbox
func UploadDatabase(databaseLocation string, credentials DropboxCredentials) error {
	return uploadDatabase(databaseLocation, dropbox.Config{
		Client:   credentials.httpClient(dropboxEndpoint),
		LogLevel: dropbox.LogInfo,
	})
}

func uploadDatabase(databaseLocation string, config dropbox.Config) (err error) {
	dropboxClient := files.New(config)

	databaseFile, err := os.Open(databaseLocation)
	if err != nil {
		return fmt.Errorf("error opening database for upload: %w", err)
	}
	defer func() { err = errors.Join(err, databaseFile.Close()) }()

	// NopCloser, as the HTTP client would otherwise close the file and closing it again is an error
	_, err = dropboxClient.Upload(newUploadArg(), io.NopCloser(databaseFile))
	if err != nil {
		return fmt.Errorf("error during file upload: %w", err)
	}
	return nil
}
