package openaiorgs

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jarcoal/httpmock"
)

func TestAPIClient_ErrorHandling(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	t.Run("ListAdminAPIKeys_NetworkError", func(t *testing.T) {
		// Mock network error
		httpmock.RegisterResponder("GET", testBaseURL+AdminAPIKeysEndpoint,
			httpmock.NewErrorResponder(http.ErrServerClosed))

		_, err := h.client.ListAdminAPIKeys(0, "")
		if err == nil {
			t.Error("Expected network error, got nil")
		}
	})

	t.Run("ListAdminAPIKeys_UnauthorizedError", func(t *testing.T) {
		// Mock 401 Unauthorized
		httpmock.RegisterResponder("GET", testBaseURL+AdminAPIKeysEndpoint,
			httpmock.NewStringResponder(401, `{"error": {"message": "Invalid API key", "type": "invalid_request_error"}}`))

		_, err := h.client.ListAdminAPIKeys(0, "")
		if err == nil {
			t.Error("Expected unauthorized error, got nil")
		}
		if !strings.Contains(err.Error(), "401") {
			t.Errorf("Expected error to mention status code 401, got: %v", err)
		}
	})

	t.Run("ListAdminAPIKeys_ServerError", func(t *testing.T) {
		// Mock 500 Internal Server Error
		httpmock.RegisterResponder("GET", testBaseURL+AdminAPIKeysEndpoint,
			httpmock.NewStringResponder(500, `{"error": {"message": "Internal server error", "type": "api_error"}}`))

		_, err := h.client.ListAdminAPIKeys(0, "")
		if err == nil {
			t.Error("Expected server error, got nil")
		}
		if !strings.Contains(err.Error(), "500") {
			t.Errorf("Expected error to mention status code 500, got: %v", err)
		}
	})

	t.Run("RetrieveAdminAPIKey_NotFound", func(t *testing.T) {
		// Mock 404 Not Found
		httpmock.RegisterResponder("GET", testBaseURL+AdminAPIKeysEndpoint+"/nonexistent",
			httpmock.NewStringResponder(404, `{"error": {"message": "API key not found", "type": "invalid_request_error"}}`))

		_, err := h.client.RetrieveAdminAPIKey("nonexistent")
		if err == nil {
			t.Error("Expected not found error, got nil")
		}
		if !strings.Contains(err.Error(), "404") {
			t.Errorf("Expected error to mention status code 404, got: %v", err)
		}
	})

	t.Run("CreateAdminAPIKey_ValidationError", func(t *testing.T) {
		// Mock 400 Bad Request for validation error
		httpmock.RegisterResponder("POST", testBaseURL+AdminAPIKeysEndpoint,
			httpmock.NewStringResponder(400, `{"error": {"message": "Invalid name parameter", "type": "invalid_request_error"}}`))

		_, err := h.client.CreateAdminAPIKey("", []string{})
		if err == nil {
			t.Error("Expected validation error, got nil")
		}
		if !strings.Contains(err.Error(), "400") {
			t.Errorf("Expected error to mention status code 400, got: %v", err)
		}
	})

	t.Run("ListUsers_MalformedJSON", func(t *testing.T) {
		// Mock response with malformed JSON
		httpmock.RegisterResponder("GET", testBaseURL+"/organization/users",
			httpmock.NewStringResponder(200, `{"object": "list", "data": [{"invalid": json}]}`))

		_, err := h.client.ListUsers(0, "")
		if err == nil {
			t.Error("Expected JSON parse error, got nil")
		}
		if !strings.Contains(err.Error(), "invalid character") {
			t.Errorf("Expected JSON parse error, got: %v", err)
		}
	})
}

func TestClientTransportAndMalformedSuccessErrors(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()
	c := h.client
	for _, tc := range []struct {
		method, path string
		call         func() error
	}{
		{"GET", "/certificates/c", func() error { _, err := c.GetCertificate("c", true); return err }},
		{"DELETE", "/certificates/c", func() error { _, err := c.DeleteCertificate("c"); return err }},
		{"GET", "/invites/i", func() error { _, err := c.RetrieveInvite("i"); return err }},
		{"POST", "/invites", func() error { _, err := c.CreateInvite("mock@example.org", "reader"); return err }},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			endpoint := testBaseURL + "/organization" + tc.path
			httpmock.RegisterResponder(tc.method, endpoint, httpmock.NewErrorResponder(http.ErrServerClosed))
			if err := tc.call(); err == nil || !strings.Contains(err.Error(), http.ErrServerClosed.Error()) {
				t.Fatalf("expected transport error, got %v", err)
			}
			httpmock.RegisterResponder(tc.method, endpoint, httpmock.NewStringResponder(200, `{"key":"synthetic-secret"`))
			if err := tc.call(); err == nil || !strings.Contains(err.Error(), "unmarshaling") || strings.Contains(err.Error(), "synthetic-secret") {
				t.Fatalf("expected decode error without payload, got %v", err)
			}
		})
	}
}

func TestPublicClientPreservesTransportAndDecodeCauses(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	httpmock.RegisterResponder("GET", testBaseURL+AdminAPIKeysEndpoint,
		httpmock.NewErrorResponder(http.ErrServerClosed))
	_, err := h.client.ListAdminAPIKeys(0, "")
	if !errors.Is(err, http.ErrServerClosed) {
		t.Fatalf("errors.Is(%v, http.ErrServerClosed) = false", err)
	}

	httpmock.RegisterResponder("GET", testBaseURL+AdminAPIKeysEndpoint, func(req *http.Request) (*http.Response, error) {
		resp, err := httpmock.NewStringResponder(http.StatusOK, `{"data":[invalid]}`)(req)
		if err != nil {
			return nil, err
		}
		resp.Header.Set("Content-Type", "application/json")
		return resp, nil
	})
	_, err = h.client.ListAdminAPIKeys(0, "")
	if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
		t.Fatalf("errors.AsType[*json.SyntaxError](%v) failed", err)
	}
}

func TestHTTPErrorOmitsBodyAndIncludesSafeRequestID(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	const secretBody = `{"error":"synthetic-secret-value"}`
	responder := func(req *http.Request) (*http.Response, error) {
		resp, err := httpmock.NewStringResponder(http.StatusUnauthorized, secretBody)(req)
		if err != nil {
			return nil, err
		}
		resp.Header.Set("X-Request-ID", "req_safe-123")
		return resp, nil
	}
	httpmock.RegisterResponder("GET", testBaseURL+AdminAPIKeysEndpoint, responder)

	_, err := h.client.ListAdminAPIKeys(0, "")
	if err == nil {
		t.Fatal("expected HTTP error")
	}
	if !strings.Contains(err.Error(), "API request failed with status code 401") {
		t.Errorf("expected status substring, got %q", err)
	}
	if !strings.Contains(err.Error(), "req_safe-123") {
		t.Errorf("expected safe request ID, got %q", err)
	}
	if strings.Contains(err.Error(), "synthetic-secret-value") {
		t.Errorf("error leaked response body: %q", err)
	}
}

func TestCertificateAndUsageErrorsOmitResponseBodies(t *testing.T) {
	for _, test := range []struct {
		name     string
		endpoint string
		request  func(*Client) error
	}{
		{
			name:     "certificate",
			endpoint: testBaseURL + OrganizationCertificatesEndpoint + "/cert_test",
			request: func(client *Client) error {
				_, err := client.GetCertificate("cert_test", false)
				return err
			},
		},
		{
			name:     "usage",
			endpoint: testBaseURL + usageCompletionsEndpoint,
			request: func(client *Client) error {
				_, err := client.GetCompletionsUsage(nil)
				return err
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := newTestHelper(t)
			defer h.cleanup()
			httpmock.RegisterResponder("GET", test.endpoint,
				httpmock.NewStringResponder(http.StatusBadRequest, `{"error":"synthetic-secret-value"}`))

			err := test.request(h.client)
			if err == nil || !strings.Contains(err.Error(), "API request failed with status code 400") {
				t.Fatalf("expected status error, got %v", err)
			}
			if strings.Contains(err.Error(), "synthetic-secret-value") {
				t.Errorf("error leaked response body: %q", err)
			}
		})
	}
}

func TestSafeRequestIDRejectsUnsafeValues(t *testing.T) {
	for _, requestID := range []string{"req_contains space", "req_line\nbreak", "req_" + strings.Repeat("a", 125), "sk-secret-value"} {
		if got := safeRequestID(requestID); got != "" {
			t.Errorf("safeRequestID(%q) = %q, want empty", requestID, got)
		}
	}
}

func TestNewClient_EdgeCases(t *testing.T) {
	t.Run("EmptyBaseURL_UsesDefault", func(t *testing.T) {
		client := NewClient("", "test-token")
		if client == nil {
			t.Error("Expected client to be created with default baseURL")
			return
		}
		// Check that it uses the default base URL
		if !strings.Contains(client.BaseURL, "api.openai.com") {
			t.Errorf("Expected default baseURL to contain 'api.openai.com', got: %s", client.BaseURL)
		}
	})

	t.Run("CustomBaseURL", func(t *testing.T) {
		customURL := "https://custom.api.com/v1"
		client := NewClient(customURL, "test-token")
		if client == nil {
			t.Error("Expected client to be created with custom baseURL")
			return
		}
		if client.BaseURL != customURL {
			t.Errorf("Expected baseURL to be %s, got: %s", customURL, client.BaseURL)
		}
	})

	t.Run("EmptyAPIKey", func(t *testing.T) {
		client := NewClient("https://api.openai.com/v1", "")
		if client == nil {
			t.Error("Expected client to be created even with empty API key")
		}
	})

	t.Run("SetRetryCount", func(t *testing.T) {
		client := NewClient("https://api.openai.com/v1", "test-token")
		// Should not panic
		client.SetRetryCount(0)
		client.SetRetryCount(5)
	})

	t.Run("GetHTTPClient", func(t *testing.T) {
		client := NewClient("https://api.openai.com/v1", "test-token")
		httpClient := client.GetHTTPClient()
		if httpClient == nil {
			t.Error("Expected non-nil http.Client")
		}
	})
}
