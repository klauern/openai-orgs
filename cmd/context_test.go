package cmd

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/urfave/cli/v3"
)

func TestCLIActionCancellationBindsRequestContext(t *testing.T) {
	h := newCmdTestHelper(t)
	h.client.SetRetryCount(2)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	httpmock.RegisterResponder(http.MethodGet, testBaseURL+"/organization/users", func(req *http.Request) (*http.Response, error) {
		cancel()
		return nil, req.Context().Err()
	})

	root := &cli.Command{
		Name:     "test",
		Commands: []*cli.Command{UsersCommand()},
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "api-key", Value: "test-token"},
			&cli.StringFlag{Name: "output", Value: OutputFormatPretty},
		},
	}
	err := root.Run(ctx, []string{"test", "users", "list"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("CLI action error = %v, want context.Canceled", err)
	}
	if calls := httpmock.GetCallCountInfo()["GET "+testBaseURL+"/organization/users"]; calls != 1 {
		t.Errorf("HTTP calls = %d, want 1 before cancellation", calls)
	}
}
