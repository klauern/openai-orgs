package mcp

import (
	"net/http"
	"testing"

	"github.com/jarcoal/httpmock"
	openaiorgs "github.com/klauern/openai-orgs"
)

func TestNewMCPServer(t *testing.T) {
	s := NewMCPServer(t.Context())
	if s == nil {
		t.Fatal("NewMCPServer returned nil")
	}
}

func TestMCPServerClientFactoriesAreScoped(t *testing.T) {
	for _, id := range []string{"first", "second"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			const base = "https://example.invalid/v1"
			transport := httpmock.NewMockTransport()
			transport.RegisterResponder(http.MethodGet, base+"/organization/projects", httpmock.NewJsonResponderOrPanic(200, emptyListResponse))
			transport.RegisterResponder(http.MethodGet, base+"/organization/projects/proj_test", httpmock.NewStringResponder(200, `{"id":"proj_test"}`))
			factory := func(token string) *openaiorgs.Client {
				if token != id {
					t.Error("request reached the wrong server factory")
				}
				client := openaiorgs.NewClient(base, token)
				client.SetRetryCount(0)
				client.GetHTTPClient().Transport = transport
				return client
			}
			s := newMCPServer(t.Context(), factory)
			ctx := withAuthToken(t.Context(), id)
			assertToolSuccess(t, callTool(t, s, ctx, "list_projects", map[string]any{}))
			for i, uri := range []string{"active-projects", "project/proj_test"} {
				read := protocolRequest(t, s, ctx, i+2, "resources/read", map[string]any{"uri": uriPrefix + uri})
				protocolResult(t, read, &struct{}{})
			}
			if got := transport.GetTotalCallCount(); got != 3 {
				t.Errorf("got %d requests, want one tool and two resource reads", got)
			}
		})
	}
}
