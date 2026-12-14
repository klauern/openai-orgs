package mcp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestGetUsageSendsUnixTimesAndBracketedProjectArray(t *testing.T) {
	client, cleanup := newToolTestClient(t)
	defer cleanup()
	var query url.Values
	httpmock.RegisterResponder("GET", "=~.*/organization/usage/completions.*", func(req *http.Request) (*http.Response, error) {
		query = req.URL.Query()
		return httpmock.NewJsonResponse(200, map[string]any{"object": "page", "data": []any{}})
	})

	s, ctx := setupToolServer(t, client)
	resp := callTool(t, s, ctx, "get_usage", map[string]any{
		"type": "completions", "startTime": "2024-01-01T00:00:00Z", "endTime": "2024-02-01T00:00:00Z",
		"projectIds": []any{"proj_1", "proj_2"},
	})
	assertToolSuccess(t, resp)
	if query.Get("start_time") != "1704067200" || query.Get("end_time") != "1706745600" {
		t.Fatalf("unexpected time query: %v", query)
	}
	if ids := query["project_ids[]"]; len(ids) != 2 || ids[0] != "proj_1" || ids[1] != "proj_2" {
		t.Fatalf("project array was not sent using bracket encoding: %v", query)
	}
}

func TestGetUsageInvalidDateRejectedBeforeRequest(t *testing.T) {
	client, cleanup := newToolTestClient(t)
	defer cleanup()
	s, ctx := setupToolServer(t, client)
	resp := callTool(t, s, ctx, "get_usage", map[string]any{"type": "completions", "startTime": "bad"})
	if _, ok := resp.(mcp.JSONRPCError); !ok {
		t.Fatalf("expected date validation error response, got %T", resp)
	}
	if httpmock.GetTotalCallCount() != 0 {
		t.Fatalf("invalid date made %d HTTP requests", httpmock.GetTotalCallCount())
	}
}

func TestGetUsageRejectsInvalidOrOutOfOrderEndTimeBeforeRequest(t *testing.T) {
	for _, endTime := range []string{"bad", "2023-12-31T23:59:59Z"} {
		t.Run(endTime, func(t *testing.T) {
			client, cleanup := newToolTestClient(t)
			defer cleanup()
			s, ctx := setupToolServer(t, client)
			resp := callTool(t, s, ctx, "get_usage", map[string]any{
				"type": "completions", "startTime": "2024-01-01T00:00:00Z", "endTime": endTime,
			})
			if _, ok := resp.(mcp.JSONRPCError); !ok {
				t.Fatalf("expected endTime validation error, got %T", resp)
			}
			if calls := httpmock.GetTotalCallCount(); calls != 0 {
				t.Fatalf("invalid endTime made %d HTTP requests", calls)
			}
		})
	}
}

func TestUsageDashboardReturnsPartialFailureDetails(t *testing.T) {
	client, cleanup := newToolTestClient(t)
	defer cleanup()
	httpmock.RegisterResponder("GET", "=~.*/organization/usage/completions.*", httpmock.NewJsonResponderOrPanic(200, map[string]any{"object": "page", "data": []any{}}))
	httpmock.RegisterResponder("GET", "=~.*/organization/usage/embeddings.*", httpmock.NewStringResponder(500, "failed"))
	httpmock.RegisterResponder("GET", "=~.*/organization/usage/images.*", httpmock.NewStringResponder(500, "failed"))

	result, err := handleUsageDashboard(t.Context(), client, nil)
	if err != nil {
		t.Fatalf("partial failures should return dashboard data and error details, got %v", err)
	}
	data, ok := result.(map[string]any)
	if !ok || data["completions"] == nil || data["errors"] == nil {
		t.Fatalf("partial dashboard result did not surface successes and failures: %#v", result)
	}
}

func TestUsageDashboardAllFailuresAreError(t *testing.T) {
	client, cleanup := newToolTestClient(t)
	defer cleanup()
	for _, endpoint := range []string{"completions", "embeddings", "images"} {
		httpmock.RegisterResponder("GET", "=~.*/organization/usage/"+endpoint+".*", httpmock.NewStringResponder(500, "failed"))
	}
	_, err := handleUsageDashboard(t.Context(), client, nil)
	if err == nil || !strings.Contains(err.Error(), "all usage dashboard requests failed") {
		t.Fatalf("expected all failures to be returned as an error, got %v", err)
	}
}
