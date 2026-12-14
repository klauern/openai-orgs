package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"

	openaiorgs "github.com/klauern/openai-orgs"
)

// Helper to create a mock admin API key
func createMockAdminAPIKey(id, name, redactedValue string, scopes []string) openaiorgs.AdminAPIKey {
	now := time.Now()
	return openaiorgs.AdminAPIKey{
		Object:        "organization.admin_api_key",
		ID:            id,
		Name:          name,
		RedactedValue: redactedValue,
		Value:         "synthetic-secret",
		CreatedAt:     openaiorgs.UnixSeconds(now),
		LastUsedAt:    openaiorgs.UnixSeconds(now),
		Scopes:        scopes,
	}
}

func TestListAdminAPIKeysCommand(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		statusCode   int
		response     any
		wantErr      bool
		wantContains []string
	}{
		{
			name:       "successful list with scopes",
			args:       []string{"admin-api-keys", "list"},
			statusCode: 200,
			response: openaiorgs.ListResponse[openaiorgs.AdminAPIKey]{
				Object: "list",
				Data: []openaiorgs.AdminAPIKey{
					createMockAdminAPIKey("key_123", "My API Key", "sk-...abc", []string{"api.read", "api.write"}),
				},
				FirstID: "key_123",
				LastID:  "key_123",
				HasMore: false,
			},
			wantContains: []string{
				"ID | Name | Redacted Value | Created At | Last Used At | Scopes",
				"key_123",
				"api.read, api.write",
			},
		},
		{
			name:       "error from API",
			args:       []string{"admin-api-keys", "list"},
			statusCode: 500,
			response:   map[string]string{"error": "API error"},
			wantErr:    true,
		},
		{
			name:       "empty list",
			args:       []string{"admin-api-keys", "list"},
			statusCode: 200,
			response: openaiorgs.ListResponse[openaiorgs.AdminAPIKey]{
				Object:  "list",
				Data:    []openaiorgs.AdminAPIKey{},
				HasMore: false,
			},
			wantContains: []string{"ID | Name | Redacted Value"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			h.mockResponse("GET", "/organization/admin_api_keys", tt.statusCode, tt.response)

			var output string
			var runErr error
			output = captureOutput(func() {
				runErr = h.runCmd(AdminAPIKeysCommand(), tt.args)
			})

			if (runErr != nil) != tt.wantErr {
				t.Errorf("runCmd() error = %v, wantErr %v", runErr, tt.wantErr)
			}

			for _, want := range tt.wantContains {
				if !strings.Contains(output, want) {
					t.Errorf("Expected output to contain %q, got: %s", want, output)
				}
			}
		})
	}
}

func TestCreateAdminAPIKeyCommand(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		statusCode   int
		response     any
		wantErr      bool
		wantContains []string
	}{
		{
			name:       "successful create",
			args:       []string{"admin-api-keys", "create", "--name", "My New Key"},
			statusCode: 200,
			response:   createMockAdminAPIKey("key_123", "My New Key", "sk-...xyz", []string{"api.read", "api.write"}),
			wantContains: []string{
				"API Key created:",
				"ID: key_123",
				"Scopes: api.read, api.write",
			},
		},
		{
			name:       "error from API",
			args:       []string{"admin-api-keys", "create", "--name", "Bad Key"},
			statusCode: 500,
			response:   map[string]string{"error": "create failed"},
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			h.mockResponse("POST", "/organization/admin_api_keys", tt.statusCode, tt.response)

			var output string
			var runErr error
			output = captureOutput(func() {
				runErr = h.runCmd(AdminAPIKeysCommand(), tt.args)
			})

			if (runErr != nil) != tt.wantErr {
				t.Errorf("runCmd() error = %v, wantErr %v", runErr, tt.wantErr)
			}

			for _, want := range tt.wantContains {
				if !strings.Contains(output, want) {
					t.Errorf("Expected output to contain %q, got: %s", want, output)
				}
			}
		})
	}
}

func TestCreateAdminAPIKeyExpiryIsSentOnWire(t *testing.T) {
	for _, expiry := range []int64{1, 31536000} {
		t.Run(fmt.Sprint(expiry), func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			var requestBody map[string]any
			httpmock.RegisterResponder("POST", testBaseURL+"/organization/admin_api_keys", func(req *http.Request) (*http.Response, error) {
				if err := json.NewDecoder(req.Body).Decode(&requestBody); err != nil {
					return nil, err
				}
				return httpmock.NewJsonResponse(200, map[string]string{"id": "key_123", "name": "Expiry key"})
			})

			args := []string{"admin-api-keys", "create", "--name", "Expiry key", "--expires-in-seconds", fmt.Sprint(expiry)}
			if err := h.runCmd(AdminAPIKeysCommand(), args); err != nil {
				t.Fatalf("run command: %v", err)
			}
			if got := requestBody["expires_in_seconds"]; got != float64(expiry) {
				t.Errorf("expires_in_seconds on wire = %v, want %d", got, expiry)
			}
			h.assertRequest("POST", "/organization/admin_api_keys", 1)
		})
	}
}

func TestCreateAdminAPIKeyRejectsLegacyScopesBeforeRequest(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	err := h.runCmd(AdminAPIKeysCommand(), []string{
		"admin-api-keys", "create", "--name", "Scoped", "--scopes", "organization.read",
	})
	if err == nil || !strings.Contains(err.Error(), "scopes are not supported") {
		t.Fatalf("expected unsupported scopes error, got %v", err)
	}
	h.assertRequest("POST", "/organization/admin_api_keys", 0)
}

func TestCreateAdminAPIKeyInvalidExpiryFailsBeforeRequest(t *testing.T) {
	for _, expiry := range []int64{0, -1, 31536001} {
		t.Run(fmt.Sprint(expiry), func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			err := h.runCmd(AdminAPIKeysCommand(), []string{
				"admin-api-keys", "create", "--name", "Invalid expiry",
				"--expires-in-seconds", fmt.Sprint(expiry),
			})
			if err == nil || !strings.Contains(err.Error(), "between 1 and 31536000") {
				t.Fatalf("expected expiry validation error, got %v", err)
			}
			h.assertRequest("POST", "/organization/admin_api_keys", 0)
		})
	}
}

func TestCreateAdminAPIKeyWritesSecretSecurely(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	path := t.TempDir() + "/admin-key"
	h.mockResponse("POST", "/organization/admin_api_keys", 200, map[string]any{"object": "api_key", "id": "key_123", "name": "New", "value": "synthetic-secret"})
	output := captureOutput(func() {
		if err := h.runCmd(AdminAPIKeysCommand(), []string{"admin-api-keys", "create", "--name", "New", "--key-file", path}); err != nil {
			t.Errorf("run command: %v", err)
		}
	})
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "synthetic-secret\n" {
		t.Fatalf("unexpected key file contents: %q", contents)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 600", info.Mode().Perm())
	}
	if strings.Contains(output, "synthetic-secret") {
		t.Errorf("secret leaked to output: %s", output)
	}
}

func TestCreateAdminAPIKeyMissingSecretFailsActionably(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	path := t.TempDir() + "/empty-key"
	h.mockResponse("POST", "/organization/admin_api_keys", 200, map[string]string{"id": "key_1", "name": "New"})
	err := h.runCmd(AdminAPIKeysCommand(), []string{"admin-api-keys", "create", "--name", "New", "--key-file", path})
	if err == nil || !strings.Contains(err.Error(), "admin API key key_1 was created") || !strings.Contains(err.Error(), "delete this resource and create a replacement") {
		t.Fatalf("expected actionable missing-secret error with resource ID, got %v", err)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Errorf("expected reservation cleanup, stat error = %v", statErr)
	}
}

func TestCreateAdminAPIKeyAPIFailureRemovesReservation(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	path := t.TempDir() + "/admin-key"
	h.mockResponse("POST", "/organization/admin_api_keys", 500, map[string]string{"error": "create failed"})
	err := h.runCmd(AdminAPIKeysCommand(), []string{"admin-api-keys", "create", "--name", "New", "--key-file", path})
	if err == nil {
		t.Fatal("expected API error")
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Errorf("expected reservation cleanup, stat error = %v", statErr)
	}
	h.assertRequest("POST", "/organization/admin_api_keys", 1)
}

func TestCreateAdminAPIKeyExistingKeyFilePreventsRequest(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	path := t.TempDir() + "/existing-key"
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := h.runCmd(AdminAPIKeysCommand(), []string{"admin-api-keys", "create", "--name", "New", "--key-file", path})
	if err == nil {
		t.Fatal("expected existing key file to fail")
	}
	h.assertRequest("POST", "/organization/admin_api_keys", 0)
	contents, _ := os.ReadFile(path)
	if string(contents) != "keep" {
		t.Errorf("existing file changed: %q", contents)
	}
}

func TestRetrieveAdminAPIKeyCommand(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		statusCode   int
		response     any
		wantErr      bool
		wantContains []string
	}{
		{
			name:       "successful retrieve",
			args:       []string{"admin-api-keys", "retrieve", "--id", "key_123"},
			statusCode: 200,
			response:   createMockAdminAPIKey("key_123", "My Key", "sk-...abc", []string{"api.read"}),
			wantContains: []string{
				"API Key details:",
				"ID: key_123",
				"Scopes: api.read",
				"Last Used At:",
			},
		},
		{
			name:       "error from API",
			args:       []string{"admin-api-keys", "retrieve", "--id", "key_999"},
			statusCode: 404,
			response:   map[string]string{"error": "key not found"},
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			keyID := tt.args[3]
			h.mockResponse("GET", "/organization/admin_api_keys/"+keyID, tt.statusCode, tt.response)

			var output string
			var runErr error
			output = captureOutput(func() {
				runErr = h.runCmd(AdminAPIKeysCommand(), tt.args)
			})

			if (runErr != nil) != tt.wantErr {
				t.Errorf("runCmd() error = %v, wantErr %v", runErr, tt.wantErr)
			}

			for _, want := range tt.wantContains {
				if !strings.Contains(output, want) {
					t.Errorf("Expected output to contain %q, got: %s", want, output)
				}
			}
		})
	}
}

func TestDeleteAdminAPIKeyCommand(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		statusCode   int
		response     any
		wantErr      bool
		wantContains []string
	}{
		{
			name:         "successful delete",
			args:         []string{"admin-api-keys", "delete", "--id", "key_123"},
			statusCode:   200,
			response:     nil,
			wantContains: []string{"API Key key_123 deleted successfully"},
		},
		{
			name:       "error from API",
			args:       []string{"admin-api-keys", "delete", "--id", "key_999"},
			statusCode: 500,
			response:   map[string]string{"error": "delete failed"},
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			keyID := tt.args[3]
			h.mockResponse("DELETE", "/organization/admin_api_keys/"+keyID, tt.statusCode, tt.response)

			var output string
			var runErr error
			output = captureOutput(func() {
				runErr = h.runCmd(AdminAPIKeysCommand(), tt.args)
			})

			if (runErr != nil) != tt.wantErr {
				t.Errorf("runCmd() error = %v, wantErr %v", runErr, tt.wantErr)
			}

			for _, want := range tt.wantContains {
				if !strings.Contains(output, want) {
					t.Errorf("Expected output to contain %q, got: %s", want, output)
				}
			}
		})
	}
}
