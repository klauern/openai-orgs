package mcp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestRegisteredProjectToolValidationAndAPIError(t *testing.T) {
	for _, tt := range []struct {
		name string
		args map[string]any
	}{
		{"bad limit", map[string]any{"limit": "many"}},
		{"null cursor", map[string]any{"after": nil}},
		{"bad activeOnly", map[string]any{"activeOnly": "sometimes"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client, cleanup := newToolTestClient(t)
			defer cleanup()
			s, ctx := setupToolServer(t, client)
			resp := callTool(t, s, ctx, "list_projects", tt.args)
			if _, ok := resp.(mcp.JSONRPCError); !ok {
				t.Fatalf("expected registered-tool validation error, got %T", resp)
			}
			if httpmock.GetTotalCallCount() != 0 {
				t.Fatal("invalid parameters reached API")
			}
		})
	}

	client, cleanup := newToolTestClient(t)
	defer cleanup()
	httpmock.RegisterResponder("GET", "=~.*/organization/projects.*", httpmock.NewStringResponder(http.StatusInternalServerError, "synthetic failure"))
	s, ctx := setupToolServer(t, client)
	resp := callTool(t, s, ctx, "list_projects", map[string]any{"limit": float64(7), "after": "proj_cursor", "activeOnly": false})
	if errResp, ok := resp.(mcp.JSONRPCError); !ok || !strings.Contains(errResp.Error.Message, "status code 500") {
		t.Fatalf("expected surfaced API error, got %#v", resp)
	}
}

func TestRegisteredListInvitesPagination(t *testing.T) {
	client, cleanup := newToolTestClient(t)
	defer cleanup()
	var got url.Values
	httpmock.RegisterResponder("GET", "=~.*/organization/invites.*", func(req *http.Request) (*http.Response, error) {
		got = req.URL.Query()
		return httpmock.NewJsonResponse(http.StatusOK, emptyListResponse)
	})
	s, ctx := setupToolServer(t, client)
	resp := callTool(t, s, ctx, "list_invites", map[string]any{"limit": float64(13), "after": "inv_cursor"})
	assertToolSuccess(t, resp)
	if got.Get("limit") != "13" || got.Get("after") != "inv_cursor" {
		t.Fatalf("optional pagination values not forwarded: %v", got)
	}
}

func TestRegisteredToolAPIErrors(t *testing.T) {
	tests := []struct {
		tool, method, path string
		args               map[string]any
	}{
		{"create_project", "POST", "/organization/projects$", map[string]any{"name": "p"}},
		{"retrieve_project", "GET", "/organization/projects/proj$", map[string]any{"id": "proj"}},
		{"modify_project", "POST", "/organization/projects/proj$", map[string]any{"id": "proj", "name": "p2"}},
		{"archive_project", "POST", "/organization/projects/proj/archive$", map[string]any{"id": "proj"}},
		{"list_project_users", "GET", "/organization/projects/proj/users", map[string]any{"projectId": "proj", "limit": float64(3), "after": "u"}},
		{"add_project_user", "POST", "/organization/projects/proj/users$", map[string]any{"projectId": "proj", "userId": "u", "role": "member"}},
		{"remove_project_user", "DELETE", "/organization/projects/proj/users/u$", map[string]any{"projectId": "proj", "userId": "u"}},
		{"retrieve_project_user", "GET", "/organization/projects/proj/users/u$", map[string]any{"projectId": "proj", "userId": "u"}},
		{"modify_project_user", "POST", "/organization/projects/proj/users/u$", map[string]any{"projectId": "proj", "userId": "u", "role": "owner"}},
		{"list_project_api_keys", "GET", "/organization/projects/proj/api_keys", map[string]any{"projectId": "proj", "limit": float64(2), "after": "key"}},
		{"delete_project_api_key", "DELETE", "/organization/projects/proj/api_keys/key$", map[string]any{"projectId": "proj", "apiKeyId": "key"}},
		{"retrieve_project_api_key", "GET", "/organization/projects/proj/api_keys/key$", map[string]any{"projectId": "proj", "apiKeyId": "key"}},
		{"list_project_service_accounts", "GET", "/organization/projects/proj/service_accounts", map[string]any{"projectId": "proj", "limit": float64(2), "after": "sa"}},
		{"create_project_service_account", "POST", "/organization/projects/proj/service_accounts$", map[string]any{"projectId": "proj", "name": "sa"}},
		{"delete_project_service_account", "DELETE", "/organization/projects/proj/service_accounts/sa$", map[string]any{"projectId": "proj", "serviceAccountId": "sa"}},
		{"retrieve_project_service_account", "GET", "/organization/projects/proj/service_accounts/sa$", map[string]any{"projectId": "proj", "serviceAccountId": "sa"}},
		{"list_users", "GET", "/organization/users", map[string]any{"limit": float64(2), "after": "u"}},
		{"retrieve_user", "GET", "/organization/users/u$", map[string]any{"userId": "u"}},
		{"delete_user", "DELETE", "/organization/users/u$", map[string]any{"userId": "u"}},
		{"modify_user_role", "POST", "/organization/users/u$", map[string]any{"userId": "u", "role": "owner"}},
		{"list_invites", "GET", "/organization/invites", map[string]any{"limit": float64(2), "after": "i"}},
		{"create_invite", "POST", "/organization/invites$", map[string]any{"email": "a@example.com", "role": "member"}},
		{"retrieve_invite", "GET", "/organization/invites/i$", map[string]any{"inviteId": "i"}},
		{"delete_invite", "DELETE", "/organization/invites/i$", map[string]any{"inviteId": "i"}},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			client, cleanup := newToolTestClient(t)
			defer cleanup()
			httpmock.RegisterResponder(tt.method, "=~.*"+tt.path, httpmock.NewStringResponder(http.StatusInternalServerError, "synthetic failure"))
			s, ctx := setupToolServer(t, client)
			resp := callTool(t, s, ctx, tt.tool, tt.args)
			if errResp, ok := resp.(mcp.JSONRPCError); !ok || !strings.Contains(errResp.Error.Message, "status code 500") {
				t.Fatalf("expected API error for %s, got %#v", tt.tool, resp)
			}
		})
	}
}

func TestRegisteredUsageTypesSurfaceAPIErrors(t *testing.T) {
	for _, usageType := range []string{
		"completions", "embeddings", "moderations", "images", "audio_speeches",
		"audio_transcriptions", "vector_stores", "code_interpreter", "costs",
	} {
		t.Run(usageType, func(t *testing.T) {
			client, cleanup := newToolTestClient(t)
			defer cleanup()
			endpoint := "/organization/usage/" + usageType
			switch usageType {
			case "code_interpreter":
				endpoint = "/organization/usage/code_interpreter_sessions"
			case "costs":
				endpoint = "/organization/costs"
			}
			httpmock.RegisterResponder("GET", "=~.*"+endpoint+".*", httpmock.NewStringResponder(http.StatusInternalServerError, "synthetic failure"))
			s, ctx := setupToolServer(t, client)
			resp := callTool(t, s, ctx, "get_usage", map[string]any{"type": usageType})
			if errResp, ok := resp.(mcp.JSONRPCError); !ok || !strings.Contains(errResp.Error.Message, "status code 500") {
				t.Fatalf("expected usage API error for %s, got %#v", usageType, resp)
			}
		})
	}
}
