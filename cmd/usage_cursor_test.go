package cmd

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/jarcoal/httpmock"
)

func TestUsagePaginationRejectsInvalidCursors(t *testing.T) {
	tests := []struct {
		name      string
		pages     []string
		nextPages []string
	}{
		{name: "missing cursor", pages: []string{"seed"}, nextPages: []string{""}},
		{name: "whitespace cursor", pages: []string{"seed"}, nextPages: []string{" \t "}},
		{name: "self cursor", pages: []string{"seed"}, nextPages: []string{"seed"}},
		{name: "cursor cycle", pages: []string{"seed", "A", "B"}, nextPages: []string{"A", "B", "A"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, action := range usageActionCases {
				t.Run(action.name, func(t *testing.T) {
					h := newCmdTestHelper(t)
					defer h.cleanup()

					var requests []string
					httpmock.RegisterResponder("GET", testBaseURL+action.endpoint, func(req *http.Request) (*http.Response, error) {
						page := req.URL.Query().Get("page")
						requests = append(requests, page)
						index := len(requests) - 1
						if index >= len(tc.pages) || page != tc.pages[index] {
							return httpmock.NewJsonResponse(http.StatusTeapot, map[string]string{"error": "unexpected pagination request"})
						}
						response := map[string]any{"object": "page", "data": []any{map[string]int{"start_time": 1704067200}}, "has_more": true}
						if tc.nextPages[index] != "" {
							response["next_page"] = tc.nextPages[index]
						}
						return httpmock.NewJsonResponse(http.StatusOK, response)
					})

					var actionErr error
					output := captureOutput(func() {
						actionErr = h.runCmd(UsageCommand(), []string{
							"usage", action.name, "--start-date", "2024-01-01T00:00:00Z", "--after", "seed", "--paginate", "--output", "json",
						})
					})
					if actionErr == nil {
						t.Fatal("expected invalid pagination cursor error")
					}
					if output != "" {
						t.Errorf("expected no partial output, got %q", output)
					}
					if !slices.Equal(requests, tc.pages) {
						t.Errorf("requested pages = %v, want %v", requests, tc.pages)
					}
					h.assertRequest("GET", action.endpoint, len(tc.pages))
				})
			}
		})
	}
}

func TestUsagePaginationReturnsLaterPageErrors(t *testing.T) {
	laterPageFailure := errors.New("later page transport failure")
	for _, action := range usageActionCases {
		t.Run(action.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			var requests []string
			httpmock.RegisterResponder("GET", testBaseURL+action.endpoint, func(req *http.Request) (*http.Response, error) {
				page := req.URL.Query().Get("page")
				requests = append(requests, page)
				if len(requests) == 1 {
					return httpmock.NewJsonResponse(http.StatusOK, map[string]any{
						"object": "page", "data": []any{map[string]int{"start_time": 1704067200}}, "has_more": true, "next_page": "later",
					})
				}
				return nil, laterPageFailure
			})

			var actionErr error
			output := captureOutput(func() {
				actionErr = h.runCmd(UsageCommand(), []string{
					"usage", action.name, "--start-date", "2024-01-01T00:00:00Z", "--after", "seed", "--paginate", "--output", "json",
				})
			})
			if !errors.Is(actionErr, laterPageFailure) {
				t.Errorf("expected underlying later-page error, got %v", actionErr)
			}
			if output != "" {
				t.Errorf("expected no partial output, got %q", output)
			}
			if len(requests) != 2 || requests[0] != "seed" || requests[1] != "later" {
				t.Errorf("requests = %v, want [seed later]", requests)
			}
			h.assertRequest("GET", action.endpoint, 2)
		})
	}
}

func TestUsageManualAfterPreservesPageMetadata(t *testing.T) {
	for _, action := range usageActionCases {
		t.Run(action.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			var query url.Values
			httpmock.RegisterResponder("GET", testBaseURL+action.endpoint, func(req *http.Request) (*http.Response, error) {
				query = req.URL.Query()
				return httpmock.NewJsonResponse(http.StatusOK, map[string]any{
					"object": "page", "data": []any{}, "has_more": true, "next_page": "next-cursor",
				})
			})

			output := captureOutput(func() {
				if err := h.runCmd(UsageCommand(), []string{
					"usage", action.name, "--start-date", "2024-01-01T00:00:00Z", "--after", "manual", "--output", "json",
				}); err != nil {
					t.Errorf("runCmd() error = %v", err)
				}
			})
			var metadata struct {
				HasMore  bool   `json:"has_more"`
				NextPage string `json:"next_page"`
			}
			if err := json.Unmarshal([]byte(output), &metadata); err != nil {
				t.Fatalf("decode response metadata: %v", err)
			}
			if !metadata.HasMore || metadata.NextPage != "next-cursor" {
				t.Errorf("metadata = %+v, want has_more=true and next_page=next-cursor", metadata)
			}
			if query.Get("page") != "manual" || query.Get("after") != "" {
				t.Errorf("query = %v, want page=manual", query)
			}
			h.assertRequest("GET", action.endpoint, 1)
		})
	}
}
