package cmd

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jarcoal/httpmock"
)

const certificateResponse = `{"object":"certificate","id":"cert_123","name":"Example","created_at":123,"certificate_details":{"valid_at":100,"expires_at":200}}`

func TestUploadCertificateCommandUsesCertificateField(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "inline", args: []string{"certificates", "org", "upload", "--name", "Example", "--content", "PEM inline"}},
		{name: "file", args: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()
			content := "PEM inline"
			if tc.name == "file" {
				file := filepath.Join(t.TempDir(), "cert.pem")
				if err := os.WriteFile(file, []byte("PEM from file"), 0o600); err != nil {
					t.Fatal(err)
				}
				content = "PEM from file"
				tc.args = []string{"certificates", "org", "upload", "--name", "Example", "--content-file", file}
			}
			httpmock.RegisterResponder("POST", testBaseURL+"/organization/certificates", func(req *http.Request) (*http.Response, error) {
				var body map[string]string
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Errorf("decode request: %v", err)
				}
				if body["certificate"] != content || body["name"] != "Example" {
					t.Errorf("request body = %#v", body)
				}
				if _, exists := body["content"]; exists {
					t.Error("request used obsolete content field")
				}
				return httpmock.NewStringResponse(200, certificateResponse), nil
			})
			output := captureOutput(func() {
				if err := h.runCmd(CertificatesCommand(), tc.args); err != nil {
					t.Errorf("run command: %v", err)
				}
			})
			if !strings.Contains(output, "ID: cert_123") {
				t.Errorf("output did not show returned certificate: %s", output)
			}
			h.assertRequest("POST", "/organization/certificates", 1)
		})
	}
}

func TestUploadCertificateRejectsMissingOrMultipleInputs(t *testing.T) {
	for _, args := range [][]string{
		{"certificates", "org", "upload", "--name", "Example"},
		{"certificates", "org", "upload", "--name", "Example", "--content", "inline", "--content-file", "file.pem"},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()
			err := h.runCmd(CertificatesCommand(), args)
			if err == nil || !strings.Contains(err.Error(), "content") {
				t.Fatalf("expected content validation error, got %v", err)
			}
			h.assertRequest("POST", "/organization/certificates", 0)
		})
	}
}

func activationResponse(ids []string, active bool, object string) string {
	data := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		data = append(data, map[string]any{"object": "organization.certificate", "id": id, "active": active})
	}
	encoded, _ := json.Marshal(map[string]any{"object": object, "data": data})
	return string(encoded)
}

func TestCertificateActivationCommandsCheckReturnedIDsAndState(t *testing.T) {
	cases := []struct {
		name, route, responseObject, output string
		args                                []string
		active                              bool
	}{
		{"org activate", "/organization/certificates/activate", "organization.certificate.activation", "Successfully activated", []string{"certificates", "org", "activate", "--certificate-ids", "cert_123,cert_456"}, true},
		{"org deactivate", "/organization/certificates/deactivate", "organization.certificate.deactivation", "Successfully deactivated", []string{"certificates", "org", "deactivate", "--certificate-ids", "cert_123,cert_456"}, false},
		{"project activate", "/organization/projects/proj_1/certificates/activate", "organization.project.certificate.activation", "Successfully activated", []string{"certificates", "project", "activate", "--project-id", "proj_1", "--certificate-ids", "cert_123,cert_456"}, true},
		{"project deactivate", "/organization/projects/proj_1/certificates/deactivate", "organization.project.certificate.deactivation", "Successfully deactivated", []string{"certificates", "project", "deactivate", "--project-id", "proj_1", "--certificate-ids", "cert_123,cert_456"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()
			httpmock.RegisterResponder("POST", testBaseURL+tc.route, httpmock.NewStringResponder(200, activationResponse([]string{"cert_123", "cert_456"}, tc.active, tc.responseObject)))
			output := captureOutput(func() {
				if err := h.runCmd(CertificatesCommand(), tc.args); err != nil {
					t.Errorf("run command: %v", err)
				}
			})
			if !strings.Contains(output, tc.output) {
				t.Errorf("unexpected output: %s", output)
			}
			h.assertRequest("POST", tc.route, 1)
		})
	}
}

func TestCertificateCommandSplitsAndTrimsCommaSeparatedIDs(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	endpoint := "/organization/certificates/activate"
	httpmock.RegisterResponder("POST", testBaseURL+endpoint, func(req *http.Request) (*http.Response, error) {
		var body struct {
			IDs []string `json:"certificate_ids"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if got, want := strings.Join(body.IDs, ","), "cert_123,cert_456,cert_123"; got != want {
			t.Errorf("certificate_ids = %v, want %v", body.IDs, want)
		}
		return httpmock.NewStringResponse(200, activationResponse([]string{"cert_123", "cert_456", "cert_123"}, true, "organization.certificate.activation")), nil
	})
	if err := h.runCmd(CertificatesCommand(), []string{"certificates", "org", "activate", "--certificate-ids", " cert_123, cert_456,cert_123 ,, "}); err != nil {
		t.Fatalf("run command: %v", err)
	}
	h.assertRequest("POST", endpoint, 1)
}

func TestCertificateActivationRejectsMissingIDsBeforeRequest(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"org activate", []string{"certificates", "org", "activate"}},
		{"org deactivate", []string{"certificates", "org", "deactivate"}},
		{"project activate", []string{"certificates", "project", "activate", "--project-id", "proj_1"}},
		{"project deactivate", []string{"certificates", "project", "deactivate", "--project-id", "proj_1"}},
	} {
		for _, ids := range []string{"", ", ,"} {
			t.Run(tc.name+"/"+ids, func(t *testing.T) {
				h := newCmdTestHelper(t)
				defer h.cleanup()
				args := append(append([]string(nil), tc.args...), "--certificate-ids", ids)
				err := h.runCmd(CertificatesCommand(), args)
				if err == nil || !strings.Contains(err.Error(), "at least one certificate ID") {
					t.Fatalf("expected missing ID error, got %v", err)
				}
				if len(httpmock.GetCallCountInfo()) != 0 {
					t.Fatalf("unexpected HTTP request: %v", httpmock.GetCallCountInfo())
				}
			})
		}
	}
}

func TestCertificateActivationRejectsMismatchedIDsForAllPaths(t *testing.T) {
	for _, tc := range []struct {
		name, route string
		args        []string
		active      bool
	}{
		{"org activate", "/organization/certificates/activate", []string{"certificates", "org", "activate", "--certificate-ids", "cert_123"}, true},
		{"org deactivate", "/organization/certificates/deactivate", []string{"certificates", "org", "deactivate", "--certificate-ids", "cert_123"}, false},
		{"project activate", "/organization/projects/proj_1/certificates/activate", []string{"certificates", "project", "activate", "--project-id", "proj_1", "--certificate-ids", "cert_123"}, true},
		{"project deactivate", "/organization/projects/proj_1/certificates/deactivate", []string{"certificates", "project", "deactivate", "--project-id", "proj_1", "--certificate-ids", "cert_123"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()
			h.mockResponse("POST", tc.route, 200, map[string]any{"data": []map[string]any{{"id": "other", "active": tc.active}}})
			err := h.runCmd(CertificatesCommand(), tc.args)
			if err == nil || !strings.Contains(err.Error(), "did not confirm certificate cert_123") {
				t.Fatalf("expected a mismatched certificate ID error, got %v", err)
			}
			h.assertRequest("POST", tc.route, 1)
		})
	}
}

func TestCertificateActivationDoesNotReportFalseSuccess(t *testing.T) {
	for _, response := range []string{
		`{"object":"organization.certificate.activation","data":[]}`,
		`{"object":"organization.certificate.activation","data":[{"id":"wrong","active":true}]}`,
		`{"object":"organization.certificate.activation","data":[{"id":"cert_123","active":false}]}`,
		`{"object":"organization.certificate.activation","data":[{"id":"cert_123"}]}`,
	} {
		t.Run(response, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()
			endpoint := "/organization/certificates/activate"
			httpmock.RegisterResponder("POST", testBaseURL+endpoint, httpmock.NewStringResponder(200, response))
			var output string
			var runErr error
			output = captureOutput(func() {
				runErr = h.runCmd(CertificatesCommand(), []string{"certificates", "org", "activate", "--certificate-ids", "cert_123"})
			})
			if runErr == nil || strings.Contains(output, "Successfully activated") {
				t.Fatalf("expected failure without success output, err=%v output=%q", runErr, output)
			}
		})
	}
}

func TestDeleteCertificateChecksReturnedID(t *testing.T) {
	for _, response := range []string{`{"object":"certificate.deleted","id":"cert_123"}`, `{"object":"certificate.deleted","id":"other"}`} {
		t.Run(response, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()
			endpoint := "/organization/certificates/cert_123"
			httpmock.RegisterResponder("DELETE", testBaseURL+endpoint, httpmock.NewStringResponder(200, response))
			var runErr error
			output := captureOutput(func() {
				runErr = h.runCmd(CertificatesCommand(), []string{"certificates", "org", "delete", "--id", "cert_123"})
			})
			if strings.Contains(response, `"id":"other"`) {
				if runErr == nil || strings.Contains(output, "deleted successfully") {
					t.Fatalf("mismatched ID reported success: err=%v output=%q", runErr, output)
				}
			} else if runErr != nil || !strings.Contains(output, "Certificate cert_123 deleted successfully") {
				t.Fatalf("expected confirmed deletion: err=%v output=%q", runErr, output)
			}
		})
	}
}

func TestListOrganizationAndProjectCertificatesCommands(t *testing.T) {
	for _, tc := range []struct {
		name, endpoint string
		args           []string
	}{
		{name: "organization", endpoint: "/organization/certificates", args: []string{"certificates", "org", "list", "--limit", "7", "--after", "cert_prev", "--order", "asc"}},
		{name: "project", endpoint: "/organization/projects/proj_1/certificates", args: []string{"certificates", "project", "list", "--project-id", "proj_1", "--limit", "7", "--after", "cert_prev", "--order", "asc"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()
			httpmock.RegisterResponder("GET", testBaseURL+tc.endpoint, func(req *http.Request) (*http.Response, error) {
				query := req.URL.Query()
				if query.Get("limit") != "7" || query.Get("after") != "cert_prev" || query.Get("order") != "asc" {
					t.Errorf("query = %v", query)
				}
				return httpmock.NewStringResponse(200, `{"object":"list","data":[{"id":"cert_true","name":"Enabled","active":true,"certificate_details":{"valid_at":100,"expires_at":200}},{"id":"cert_false","name":"Disabled","active":false,"certificate_details":{"valid_at":100,"expires_at":200}},{"id":"cert_unknown","name":"Unknown","certificate_details":{"valid_at":100,"expires_at":200}}]}`), nil
			})
			output := captureOutput(func() {
				if err := h.runCmd(CertificatesCommand(), tc.args); err != nil {
					t.Errorf("run command: %v", err)
				}
			})
			for _, expected := range []string{"cert_true", "Enabled", "Yes", "cert_false", "Disabled", "No", "cert_unknown", "Unknown", "N/A"} {
				if !strings.Contains(output, expected) {
					t.Errorf("list output missing %q: %q", expected, output)
				}
			}
			h.assertRequest("GET", tc.endpoint, 1)
		})
	}
}

func TestGetCertificateWithContentCommand(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	endpoint := "/organization/certificates/cert_123"
	httpmock.RegisterResponder("GET", testBaseURL+endpoint, func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("include") != "content" {
			t.Errorf("query = %v", req.URL.Query())
		}
		return httpmock.NewStringResponse(200, `{"id":"cert_123","name":"Example","certificate_details":{"valid_at":100,"expires_at":200,"content":"PEM included"}}`), nil
	})
	output := captureOutput(func() {
		if err := h.runCmd(CertificatesCommand(), []string{"certificates", "org", "get", "--id", "cert_123", "--include-content"}); err != nil {
			t.Errorf("run command: %v", err)
		}
	})
	if !strings.Contains(output, "PEM included") {
		t.Errorf("content missing from output: %q", output)
	}
	h.assertRequest("GET", endpoint, 1)
}

func TestModifyCertificateCommand(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	endpoint := "/organization/certificates/cert_123"
	httpmock.RegisterResponder("POST", testBaseURL+endpoint, func(req *http.Request) (*http.Response, error) {
		var body map[string]string
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if body["name"] != "Renamed" {
			t.Errorf("request body = %#v", body)
		}
		return httpmock.NewStringResponse(200, `{"id":"cert_123","name":"Renamed","certificate_details":{"valid_at":100,"expires_at":200}}`), nil
	})
	output := captureOutput(func() {
		if err := h.runCmd(CertificatesCommand(), []string{"certificates", "org", "modify", "--id", "cert_123", "--name", "Renamed"}); err != nil {
			t.Errorf("run command: %v", err)
		}
	})
	if !strings.Contains(output, "Renamed") {
		t.Errorf("modify output = %q", output)
	}
	h.assertRequest("POST", endpoint, 1)
}

func TestCertificateCommandsReturnAPIAndInputErrors(t *testing.T) {
	for _, tc := range []struct {
		name, method, endpoint, want string
		args                         []string
	}{
		{"org list API error", "GET", "/organization/certificates", "list organization certificates", []string{"certificates", "org", "list"}},
		{"project list API error", "GET", "/organization/projects/proj_1/certificates", "list project certificates", []string{"certificates", "project", "list", "--project-id", "proj_1"}},
		{"upload API error", "POST", "/organization/certificates", "upload certificate", []string{"certificates", "org", "upload", "--name", "Example", "--content", "PEM"}},
		{"get API error", "GET", "/organization/certificates/cert_123", "get certificate", []string{"certificates", "org", "get", "--id", "cert_123"}},
		{"modify API error", "POST", "/organization/certificates/cert_123", "modify certificate", []string{"certificates", "org", "modify", "--id", "cert_123", "--name", "New"}},
		{"org activate API error", "POST", "/organization/certificates/activate", "activate certificates", []string{"certificates", "org", "activate", "--certificate-ids", "cert_123"}},
		{"org deactivate API error", "POST", "/organization/certificates/deactivate", "deactivate certificates", []string{"certificates", "org", "deactivate", "--certificate-ids", "cert_123"}},
		{"project activate API error", "POST", "/organization/projects/proj_1/certificates/activate", "activate project certificates", []string{"certificates", "project", "activate", "--project-id", "proj_1", "--certificate-ids", "cert_123"}},
		{"project deactivate API error", "POST", "/organization/projects/proj_1/certificates/deactivate", "deactivate project certificates", []string{"certificates", "project", "deactivate", "--project-id", "proj_1", "--certificate-ids", "cert_123"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()
			h.mockResponse(tc.method, tc.endpoint, 400, map[string]string{"error": "synthetic failure"})
			err := h.runCmd(CertificatesCommand(), tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want context %q", err, tc.want)
			}
			h.assertRequest(tc.method, tc.endpoint, 1)
		})
	}

	t.Run("unreadable content file", func(t *testing.T) {
		h := newCmdTestHelper(t)
		defer h.cleanup()
		err := h.runCmd(CertificatesCommand(), []string{"certificates", "org", "upload", "--name", "Example", "--content-file", filepath.Join(t.TempDir(), "missing.pem")})
		if err == nil || !strings.Contains(err.Error(), "failed to read certificate file") {
			t.Fatalf("error = %v, want file read failure", err)
		}
		h.assertRequest("POST", "/organization/certificates", 0)
	})
}

func TestDeleteCertificateRejectsUnconfirmedResponses(t *testing.T) {
	for _, response := range []string{
		`{}`, `{"object":"other","id":"cert_123","deleted":true}`,
		`{"object":"certificate.deleted","id":"other","deleted":true}`,
		`{"object":"certificate.deleted","id":"cert_123","deleted":false}`,
	} {
		t.Run(response, func(t *testing.T) {
			h := newCmdTestHelper(t)
			defer h.cleanup()
			endpoint := "/organization/certificates/cert_123"
			httpmock.RegisterResponder("DELETE", testBaseURL+endpoint, httpmock.NewStringResponder(200, response))
			var output string
			var err error
			output = captureOutput(func() {
				err = h.runCmd(CertificatesCommand(), []string{"certificates", "org", "delete", "--id", "cert_123"})
			})
			if err == nil || strings.Contains(output, "deleted successfully") {
				t.Fatalf("unconfirmed delete reported success: err=%v output=%q", err, output)
			}
			h.assertRequest("DELETE", endpoint, 1)
		})
	}
}

func TestCertificateCommandAPIErrorIsReturned(t *testing.T) {
	h := newCmdTestHelper(t)
	defer h.cleanup()
	endpoint := "/organization/certificates/activate"
	httpmock.RegisterResponder("POST", testBaseURL+endpoint, httpmock.NewStringResponder(400, `{"error":"invalid certificate"}`))
	var runErr error
	output := captureOutput(func() {
		runErr = h.runCmd(CertificatesCommand(), []string{"certificates", "org", "activate", "--certificate-ids", "cert_123"})
	})
	if runErr == nil || strings.Contains(output, "Successfully activated") {
		t.Fatalf("API failure reported success: err=%v output=%q", runErr, output)
	}
}
