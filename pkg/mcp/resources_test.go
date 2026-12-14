package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jarcoal/httpmock"
	openaiorgs "github.com/klauern/openai-orgs"
	"github.com/mark3labs/mcp-go/mcp"
)

// Project represents an OpenAI project for testing.
type Project struct {
	ID   string
	Name string
}

// ProjectList represents a list of projects for testing.
type ProjectList struct {
	Data []Project
}

func TestHandleActiveProjects(t *testing.T) {
	client := openaiorgs.NewClient("https://api.openai.com/v1", "test-token")
	client.SetRetryCount(0)
	httpmock.ActivateNonDefault(client.GetHTTPClient())
	defer httpmock.DeactivateAndReset()

	const endpoint = "https://api.openai.com/v1/organization/projects?after=cursor_123&limit=20"
	httpmock.RegisterResponder(http.MethodGet, endpoint, httpmock.NewStringResponder(http.StatusOK,
		`{"object":"list","data":[{"id":"test_proj","name":"Test Project","status":"active"}],"first_id":"test_proj","last_id":"test_proj","has_more":false}`))

	result, err := handleActiveProjects(t.Context(), client, map[string]any{
		"pagination": map[string]any{"limit": float64(20), "after": "cursor_123"},
	})
	if err != nil {
		t.Fatalf("handleActiveProjects returned an error: %v", err)
	}
	projects, ok := result.(*openaiorgs.ListResponse[openaiorgs.Project])
	if !ok {
		t.Fatalf("result has type %T, want *openaiorgs.ListResponse[openaiorgs.Project]", result)
	}
	if len(projects.Data) != 1 || projects.Data[0].ID != "test_proj" {
		t.Fatalf("unexpected project response: %#v", projects.Data)
	}
	info := httpmock.GetCallCountInfo()
	if info["GET "+endpoint] != 1 {
		t.Fatalf("expected GET %s once; calls: %#v", endpoint, info)
	}
	for call := range info {
		if call != "GET "+endpoint {
			t.Errorf("unexpected request %q", call)
		}
	}
}

func TestCreateResourceHandlerReturnsJSONForAuthenticatedRequest(t *testing.T) {
	const uri = "openai-orgs://test-resource"
	handler := createResourceHandlerWithFactory(func(_ context.Context, client *openaiorgs.Client, _ map[string]any) (any, error) {
		if client == nil {
			t.Fatal("resource handler received a nil API client")
		}
		return &ProjectList{Data: []Project{{ID: "test_proj", Name: "Test Project"}}}, nil
	}, "application/json", defaultClientFactory)

	ctx := withAuthToken(t.Context(), "test-token")
	contents, err := handler(ctx, mcp.ReadResourceRequest{Params: mcp.ReadResourceParams{URI: uri}})
	if err != nil {
		t.Fatalf("resource read failed: %v", err)
	}
	if len(contents) != 1 {
		t.Fatalf("got %d resource contents, want 1", len(contents))
	}
	text, ok := contents[0].(*mcp.TextResourceContents)
	if !ok {
		t.Fatalf("content type %T, want *mcp.TextResourceContents", contents[0])
	}
	if text.URI != uri || text.MIMEType != "application/json" {
		t.Fatalf("unexpected resource metadata: %#v", text)
	}
	var decoded ProjectList
	if err := json.Unmarshal([]byte(text.Text), &decoded); err != nil {
		t.Fatalf("resource text is not valid JSON: %v", err)
	}
	if len(decoded.Data) != 1 || decoded.Data[0].ID != "test_proj" {
		t.Fatalf("unexpected JSON resource data: %#v", decoded)
	}
}

func TestGetPaginationFromParams(t *testing.T) {
	tests := []struct {
		name      string
		params    map[string]any
		wantLimit int
		wantAfter string
	}{
		{"default values", map[string]any{}, defaultPageSize, ""},
		{"custom limit", map[string]any{"pagination": map[string]any{"limit": float64(50)}}, 50, ""},
		{"custom after", map[string]any{"pagination": map[string]any{"after": "cursor_123"}}, defaultPageSize, "cursor_123"},
		{"both set", map[string]any{"pagination": map[string]any{"limit": float64(30), "after": "cursor_456"}}, 30, "cursor_456"},
		{"negative limit uses default", map[string]any{"pagination": map[string]any{"limit": float64(-5)}}, defaultPageSize, ""},
		{"limit over max capped", map[string]any{"pagination": map[string]any{"limit": float64(500)}}, maxPageSize, ""},
		{"zero limit uses default", map[string]any{"pagination": map[string]any{"limit": float64(0)}}, defaultPageSize, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			limit, after := getPaginationFromParams(tc.params)
			if limit != tc.wantLimit {
				t.Errorf("limit = %d, want %d", limit, tc.wantLimit)
			}
			if after != tc.wantAfter {
				t.Errorf("after = %q, want %q", after, tc.wantAfter)
			}
		})
	}
}
