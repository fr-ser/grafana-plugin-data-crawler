package backup

import (
	"testing"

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
