package cmd

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jarcoal/httpmock"
)

func TestUsagePaginationPreservesFiltersAndUsesPage(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()

	var requests []url.Values
	httpmock.RegisterResponder("GET", testBaseURL+"/organization/usage/completions", func(req *http.Request) (*http.Response, error) {
		requests = append(requests, req.URL.Query())
		if len(requests) == 1 {
			return httpmock.NewJsonResponse(200, map[string]any{
				"object": "page", "data": []any{}, "has_more": true, "next_page": "cursor-2",
			})
		}
		return httpmock.NewJsonResponse(200, map[string]any{"object": "page", "data": []any{}, "has_more": false})
	})

	output := captureOutput(func() {
		if err := h.runCmd(UsageCommand(), []string{
			"usage", "completions", "--start-date", "2024-01-01T00:00:00Z",
			"--end-date", "2024-02-01T00:00:00Z", "--project-id", "proj_1", "--project-id", "proj_2", "--paginate",
		}); err != nil {
			t.Errorf("runCmd() error = %v", err)
		}
	})
	if len(requests) != 2 {
		t.Fatalf("expected two requests, got %d", len(requests))
	}
	for i, query := range requests {
		if got := query.Get("start_time"); got != "1704067200" {
			t.Errorf("request %d start_time = %q", i+1, got)
		}
		if got := query.Get("end_time"); got != "1706745600" {
			t.Errorf("request %d end_time = %q", i+1, got)
		}
		if got := query["project_ids[]"]; len(got) != 2 || got[0] != "proj_1" || got[1] != "proj_2" {
			t.Errorf("request %d project_ids[] = %q", i+1, got)
		}
		if i == 0 && query.Get("page") != "" {
			t.Errorf("first request unexpectedly has page=%q", query.Get("page"))
		}
		if i == 1 && query.Get("page") != "cursor-2" {
			t.Errorf("second request page = %q, want cursor-2", query.Get("page"))
		}
		if query.Get("after") != "" {
			t.Errorf("request used unsupported after parameter: %v", query)
		}
	}
	if !strings.Contains(output, "Total records: 0") {
		t.Errorf("expected aggregated output, got %q", output)
	}
}

func TestUsageInvalidDateRejectedBeforeRequest(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()

	err := h.runCmd(UsageCommand(), []string{"usage", "completions", "--start-date", "not-a-date"})
	if err == nil || !strings.Contains(err.Error(), "invalid --start-date") {
		t.Fatalf("expected start date validation error, got %v", err)
	}
	h.assertRequest("GET", "/organization/usage/completions", 0)
}

func TestUsageEndDateMustBeAfterStartDate(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()

	err := h.runCmd(UsageCommand(), []string{
		"usage", "completions", "--start-date", "2024-01-02T00:00:00Z", "--end-date", "2024-01-01T00:00:00Z",
	})
	if err == nil || !strings.Contains(err.Error(), "must be after") {
		t.Fatalf("expected range validation error, got %v", err)
	}
	h.assertRequest("GET", "/organization/usage/completions", 0)
}

func TestUsageMalformedResponseReturnsError(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	httpmock.RegisterResponder("GET", testBaseURL+"/organization/usage/completions", func(*http.Request) (*http.Response, error) {
		response := httpmock.NewStringResponse(200, `{invalid`)
		response.Header.Set("Content-Type", "application/json")
		return response, nil
	})

	err := h.runCmd(UsageCommand(), []string{"usage", "completions", "--start-date", "2024-01-01T00:00:00Z"})
	if err == nil || !strings.Contains(err.Error(), "unmarshaling") {
		t.Fatalf("expected malformed response error, got %v", err)
	}
}

func TestUsageManualAfterIsSentAsPage(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	var query url.Values
	httpmock.RegisterResponder("GET", testBaseURL+"/organization/usage/completions", func(req *http.Request) (*http.Response, error) {
		query = req.URL.Query()
		return httpmock.NewJsonResponse(200, map[string]any{"object": "page", "data": []any{}, "has_more": false})
	})

	output := captureOutput(func() {
		if err := h.runCmd(UsageCommand(), []string{
			"usage", "completions", "--start-date", "2024-01-01T00:00:00Z", "--after", "manual-cursor",
		}); err != nil {
			t.Errorf("runCmd() error = %v", err)
		}
	})
	_ = output
	if query.Get("page") != "manual-cursor" || query.Get("after") != "" {
		t.Fatalf("manual cursor query = %v, want page=manual-cursor", query)
	}
}
