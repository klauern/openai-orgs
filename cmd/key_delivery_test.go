package cmd

import (
	"errors"
	"strings"
	"testing"
)

type failingKeyFile struct {
	writeErr error
	closeErr error
}

func (f failingKeyFile) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return len(p), nil
}

func (f failingKeyFile) Close() error {
	return f.closeErr
}

func TestWriteOneTimeKeyFailureIncludesSafeRecovery(t *testing.T) {
	for _, tt := range []struct {
		name string
		file failingKeyFile
		want string
	}{
		{name: "write", file: failingKeyFile{writeErr: errors.New("disk full")}, want: "write key file"},
		{name: "close", file: failingKeyFile{closeErr: errors.New("close failed")}, want: "close key file"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := keyDeliveryFailure("admin API key", "key_safe", writeOneTimeKey(tt.file, "synthetic-secret"))
			if err == nil {
				t.Fatal("expected key delivery error")
			}
			for _, want := range []string{tt.want, "admin API key key_safe was created", "delete this resource and create a replacement"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
			if strings.Contains(err.Error(), "synthetic-secret") {
				t.Errorf("secret leaked in error: %v", err)
			}
		})
	}
}
