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
