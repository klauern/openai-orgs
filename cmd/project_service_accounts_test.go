package cmd

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestListProjectServiceAccountsCommand(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		statusCode   int
		response     any
		wantErr      bool
		wantContains []string
	}{
		{
			name:         "successful list",
			args:         []string{"project-service-accounts", "list", "--project-id", "proj_123"},
			statusCode:   200,
			response:     json.RawMessage(`{"object":"list","data":[{"object":"project_service_account","id":"sa_1","name":"My Service Account","role":"member","created_at":1700000000}],"first_id":"sa_1","last_id":"sa_1","has_more":false}`),
			wantContains: []string{"ID | Name | Created At", "sa_1", "My Service Account"},
		},
		{
			name:         "empty list",
			args:         []string{"project-service-accounts", "list", "--project-id", "proj_123"},
			statusCode:   200,
			response:     json.RawMessage(`{"object":"list","data":[]}`),
			wantContains: []string{"ID | Name | Created At"},
		},
		{
			name:       "error from API",
			args:       []string{"project-service-accounts", "list", "--project-id", "proj_123"},
			statusCode: 500,
			response:   map[string]string{"error": "API error"},
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			h.mockResponse("GET", "/organization/projects/proj_123/service_accounts", tt.statusCode, tt.response)

			var output string
			var runErr error
			output = captureOutput(func() {
				runErr = h.runCmd(ProjectServiceAccountsCommand(), tt.args)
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

func TestCreateProjectServiceAccountCommand(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		statusCode   int
		response     any
		wantErr      bool
		wantContains []string
	}{
		{
			name:         "successful create",
			args:         []string{"project-service-accounts", "create", "--project-id", "proj_123", "--name", "New SA"},
			statusCode:   200,
			response:     json.RawMessage(`{"object":"project_service_account","id":"sa_new","name":"New SA","role":"member","created_at":1700000000}`),
			wantContains: []string{"Project Service Account created:", "sa_new", "New SA"},
		},
		{
			name:       "error from API",
			args:       []string{"project-service-accounts", "create", "--project-id", "proj_123", "--name", "Bad SA"},
			statusCode: 500,
			response:   map[string]string{"error": "creation failed"},
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			h.mockResponse("POST", "/organization/projects/proj_123/service_accounts", tt.statusCode, tt.response)

			var output string
			var runErr error
			output = captureOutput(func() {
				runErr = h.runCmd(ProjectServiceAccountsCommand(), tt.args)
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

func TestCreateProjectServiceAccountWritesSecretSecurely(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	path := t.TempDir() + "/service-account-key"
	h.mockResponse("POST", "/organization/projects/proj_123/service_accounts", 200, json.RawMessage(`{"object":"project_service_account","id":"sa_new","name":"New SA","role":"member","created_at":1700000000,"api_key":{"object":"project_service_account_api_key","id":"key_1","value":"synthetic-service-secret","created_at":1700000000}}`))
	output := captureOutput(func() {
		if err := h.runCmd(ProjectServiceAccountsCommand(), []string{"project-service-accounts", "create", "--project-id", "proj_123", "--name", "New SA", "--key-file", path}); err != nil {
			t.Errorf("run command: %v", err)
		}
	})
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "synthetic-service-secret\n" {
		t.Fatalf("unexpected key file contents: %q", contents)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 600", info.Mode().Perm())
	}
	if strings.Contains(output, "synthetic-service-secret") {
		t.Errorf("secret leaked to output: %s", output)
	}
}

func TestCreateProjectServiceAccountKeyFileFailures(t *testing.T) {
	t.Run("existing file prevents request and is preserved", func(t *testing.T) {
		h := newCmdTestHelper(t)
		defer h.cleanup()
		path := t.TempDir() + "/existing-key"
		if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		err := h.runCmd(ProjectServiceAccountsCommand(), []string{"project-service-accounts", "create", "--project-id", "proj_123", "--name", "New SA", "--key-file", path})
		if err == nil {
			t.Fatal("expected existing key file to fail")
		}
		h.assertRequest("POST", "/organization/projects/proj_123/service_accounts", 0)
		contents, readErr := os.ReadFile(path)
		if readErr != nil || string(contents) != "keep" {
			t.Errorf("existing file changed: %q, err=%v", contents, readErr)
		}
	})

	t.Run("missing API key removes reservation", func(t *testing.T) {
		h := newCmdTestHelper(t)
		defer h.cleanup()
		path := t.TempDir() + "/service-account-key"
		h.mockResponse("POST", "/organization/projects/proj_123/service_accounts", 200, json.RawMessage(`{"object":"project_service_account","id":"sa_new","name":"New SA"}`))
		err := h.runCmd(ProjectServiceAccountsCommand(), []string{"project-service-accounts", "create", "--project-id", "proj_123", "--name", "New SA", "--key-file", path})
		if err == nil || !strings.Contains(err.Error(), "project service account sa_new was created") || !strings.Contains(err.Error(), "delete this resource and create a replacement") {
			t.Fatalf("expected actionable missing-secret error with resource ID, got %v", err)
		}
		if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
			t.Errorf("expected reservation cleanup, stat error = %v", statErr)
		}
		h.assertRequest("POST", "/organization/projects/proj_123/service_accounts", 1)
	})

	t.Run("API failure removes reservation", func(t *testing.T) {
		h := newCmdTestHelper(t)
		defer h.cleanup()
		path := t.TempDir() + "/service-account-key"
		h.mockResponse("POST", "/organization/projects/proj_123/service_accounts", 500, map[string]string{"error": "creation failed"})
		err := h.runCmd(ProjectServiceAccountsCommand(), []string{"project-service-accounts", "create", "--project-id", "proj_123", "--name", "New SA", "--key-file", path})
		if err == nil {
			t.Fatal("expected API error")
		}
		if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
			t.Errorf("expected reservation cleanup, stat error = %v", statErr)
		}
		h.assertRequest("POST", "/organization/projects/proj_123/service_accounts", 1)
	})
}

func TestRetrieveProjectServiceAccountCommand(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		statusCode   int
		response     any
		wantErr      bool
		wantContains []string
	}{
		{
			name:         "successful retrieve",
			args:         []string{"project-service-accounts", "retrieve", "--project-id", "proj_123", "--id", "sa_1"},
			statusCode:   200,
			response:     json.RawMessage(`{"object":"project_service_account","id":"sa_1","name":"My SA","role":"member","created_at":1700000000}`),
			wantContains: []string{"Project Service Account details:", "sa_1", "My SA"},
		},
		{
			name:       "error from API",
			args:       []string{"project-service-accounts", "retrieve", "--project-id", "proj_123", "--id", "sa_1"},
			statusCode: 404,
			response:   map[string]string{"error": "not found"},
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			h.mockResponse("GET", "/organization/projects/proj_123/service_accounts/sa_1", tt.statusCode, tt.response)

			var output string
			var runErr error
			output = captureOutput(func() {
				runErr = h.runCmd(ProjectServiceAccountsCommand(), tt.args)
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

func TestDeleteProjectServiceAccountCommand(t *testing.T) {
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
			args:         []string{"project-service-accounts", "delete", "--project-id", "proj_123", "--id", "sa_1"},
			statusCode:   200,
			response:     nil,
			wantContains: []string{"Project Service Account sa_1 deleted successfully"},
		},
		{
			name:       "error from API",
			args:       []string{"project-service-accounts", "delete", "--project-id", "proj_123", "--id", "sa_1"},
			statusCode: 500,
			response:   map[string]string{"error": "delete failed"},
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()

			h.mockResponse("DELETE", "/organization/projects/proj_123/service_accounts/sa_1", tt.statusCode, tt.response)

			var output string
			var runErr error
			output = captureOutput(func() {
				runErr = h.runCmd(ProjectServiceAccountsCommand(), tt.args)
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
