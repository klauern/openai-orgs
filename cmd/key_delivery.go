package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/urfave/cli/v3"
)

func keyFileFlag() cli.Flag {
	return &cli.StringFlag{Name: "key-file", Usage: "Write the one-time secret to a new file (mode 0600)"}
}

func warnKeyFileOmitted(kind string) {
	fmt.Fprintf(os.Stderr, "WARNING: %s secret will not be displayed; use --key-file to save it securely\n", kind)
}

// prepareOneTimeKeyFile reserves the destination before creating a remote key.
func prepareOneTimeKeyFile(path string) (*os.File, error) {
	if path == "" {
		return nil, nil
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create key file %q: %w", path, err)
	}
	return file, nil
}

func writeOneTimeKey(file io.WriteCloser, value string) error {
	if value == "" {
		return fmt.Errorf("the API returned no one-time secret; no key was saved")
	}
	if _, err := io.WriteString(file, value+"\n"); err != nil {
		return fmt.Errorf("write key file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close key file: %w", err)
	}
	return nil
}

func keyDeliveryFailure(resource, id string, err error) error {
	return fmt.Errorf("%s %s was created, but its one-time secret could not be saved: %w; the secret cannot be recovered, so delete this resource and create a replacement", resource, id, err)
}

func cleanupOneTimeKeyFile(path string, file *os.File) {
	_ = file.Close()
	_ = os.Remove(path)
}
