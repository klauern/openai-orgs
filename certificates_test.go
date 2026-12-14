package openaiorgs

import (
	"strings"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
)

func TestListOrganizationCertificates(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	// Mock response data
	now := time.Now()
	activeTrue := true
	mockCertificates := []Certificate{
		{
			Object:    "certificate",
			ID:        "cert_123",
			Name:      "Test Certificate",
			Active:    &activeTrue,
			CreatedAt: UnixSeconds(now),
			CertificateDetails: CertificateDetails{
				ValidAt:   UnixSeconds(now),
				ExpiresAt: UnixSeconds(now.Add(365 * 24 * time.Hour)),
			},
		},
	}

	// Register mock response
	response := ListResponse[Certificate]{
		Object:  "list",
		Data:    mockCertificates,
		FirstID: "cert_123",
		LastID:  "cert_123",
		HasMore: false,
	}
	h.mockResponse("GET", OrganizationCertificatesEndpoint, 200, response)

	// Make the API call
	certificates, err := h.client.ListOrganizationCertificates(10, "", "desc")
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
		return
	}
	if len(certificates.Data) != 1 {
		t.Errorf("Expected 1 certificate, got %d", len(certificates.Data))
		return
	}
	if mockCertificates[0].ID != certificates.Data[0].ID {
		t.Errorf("Expected ID %s, got %s", mockCertificates[0].ID, certificates.Data[0].ID)
	}
	if mockCertificates[0].Name != certificates.Data[0].Name {
		t.Errorf("Expected Name %s, got %s", mockCertificates[0].Name, certificates.Data[0].Name)
	}
	if *mockCertificates[0].Active != *certificates.Data[0].Active {
		t.Errorf("Expected Active %v, got %v", *mockCertificates[0].Active, *certificates.Data[0].Active)
	}
}

func TestUploadCertificate(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	// Mock response data
	now := time.Now()
	mockCertificate := Certificate{
		Object:    "certificate",
		ID:        "cert_123",
		Name:      "Test Certificate",
		CreatedAt: UnixSeconds(now),
		CertificateDetails: CertificateDetails{
			ValidAt:   UnixSeconds(now),
			ExpiresAt: UnixSeconds(now.Add(365 * 24 * time.Hour)),
		},
	}

	// Register mock response
	h.mockResponse("POST", OrganizationCertificatesEndpoint, 200, mockCertificate)

	// Make the API call
	certificate, err := h.client.UploadCertificate("-----BEGIN CERTIFICATE-----\ntest\n-----END CERTIFICATE-----", "Test Certificate")
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
		return
	}
	if mockCertificate.ID != certificate.ID {
		t.Errorf("Expected ID %s, got %s", mockCertificate.ID, certificate.ID)
	}
	if mockCertificate.Name != certificate.Name {
		t.Errorf("Expected Name %s, got %s", mockCertificate.Name, certificate.Name)
	}
}

func TestGetCertificate(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	// Mock response data
	now := time.Now()
	mockCertificate := Certificate{
		Object:    "certificate",
		ID:        "cert_123",
		Name:      "Test Certificate",
		CreatedAt: UnixSeconds(now),
		CertificateDetails: CertificateDetails{
			ValidAt:   UnixSeconds(now),
			ExpiresAt: UnixSeconds(now.Add(365 * 24 * time.Hour)),
		},
	}

	// Register mock response
	h.mockResponse("GET", OrganizationCertificatesEndpoint+"/cert_123", 200, mockCertificate)

	// Make the API call
	certificate, err := h.client.GetCertificate("cert_123", false)
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
		return
	}
	if mockCertificate.ID != certificate.ID {
		t.Errorf("Expected ID %s, got %s", mockCertificate.ID, certificate.ID)
	}
	if mockCertificate.Name != certificate.Name {
		t.Errorf("Expected Name %s, got %s", mockCertificate.Name, certificate.Name)
	}
}

func TestGetCertificateWithContent(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	// Mock response data
	now := time.Now()
	certContent := "-----BEGIN CERTIFICATE-----\ntest\n-----END CERTIFICATE-----"
	mockCertificate := Certificate{
		Object:    "certificate",
		ID:        "cert_123",
		Name:      "Test Certificate",
		CreatedAt: UnixSeconds(now),
		CertificateDetails: CertificateDetails{
			ValidAt:   UnixSeconds(now),
			ExpiresAt: UnixSeconds(now.Add(365 * 24 * time.Hour)),
			Content:   &certContent,
		},
	}

	// Register mock response
	h.mockResponse("GET", OrganizationCertificatesEndpoint+"/cert_123", 200, mockCertificate)

	// Make the API call
	certificate, err := h.client.GetCertificate("cert_123", true)
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
		return
	}
	if mockCertificate.ID != certificate.ID {
		t.Errorf("Expected ID %s, got %s", mockCertificate.ID, certificate.ID)
	}
	if certificate.CertificateDetails.Content == nil {
		t.Error("Expected certificate content to be present")
		return
	}
	if *certificate.CertificateDetails.Content != certContent {
		t.Errorf("Expected content %s, got %s", certContent, *certificate.CertificateDetails.Content)
	}
}

func TestGetAndDeleteCertificatePreserveClientErrorStatusWithoutBody(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		call         func(*Client) error
	}{
		{"get", "GET", func(c *Client) error { _, err := c.GetCertificate("cert_123", true); return err }},
		{"delete", "DELETE", func(c *Client) error { _, err := c.DeleteCertificate("cert_123"); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHelper(t)
			defer h.cleanup()
			endpoint := OrganizationCertificatesEndpoint + "/cert_123"
			httpmock.RegisterResponder(tc.method, testBaseURL+endpoint, httpmock.NewStringResponder(404, `{"secret":"must not leak"}`))
			err := tc.call(h.client)
			if err == nil || !strings.Contains(err.Error(), "status code 404") || strings.Contains(err.Error(), "must not leak") {
				t.Fatalf("error = %v, want status 404 without response body", err)
			}
		})
	}
}

func TestModifyCertificate(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	// Mock response data
	now := time.Now()
	mockCertificate := Certificate{
		Object:    "certificate",
		ID:        "cert_123",
		Name:      "Updated Certificate",
		CreatedAt: UnixSeconds(now),
		CertificateDetails: CertificateDetails{
			ValidAt:   UnixSeconds(now),
			ExpiresAt: UnixSeconds(now.Add(365 * 24 * time.Hour)),
		},
	}

	// Register mock response
	h.mockResponse("POST", OrganizationCertificatesEndpoint+"/cert_123", 200, mockCertificate)

	// Make the API call
	certificate, err := h.client.ModifyCertificate("cert_123", "Updated Certificate")
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
		return
	}
	if mockCertificate.ID != certificate.ID {
		t.Errorf("Expected ID %s, got %s", mockCertificate.ID, certificate.ID)
	}
	if mockCertificate.Name != certificate.Name {
		t.Errorf("Expected Name %s, got %s", mockCertificate.Name, certificate.Name)
	}
}

func TestDeleteCertificate(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	// Mock response data
	mockResponse := CertificateDeletedResponse{
		Object: "certificate.deleted",
		ID:     "cert_123",
	}

	// Register mock response
	h.mockResponse("DELETE", OrganizationCertificatesEndpoint+"/cert_123", 200, mockResponse)

	// Make the API call
	response, err := h.client.DeleteCertificate("cert_123")
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
		return
	}
	if mockResponse.ID != response.ID {
		t.Errorf("Expected ID %s, got %s", mockResponse.ID, response.ID)
	}
	if mockResponse.Object != response.Object {
		t.Errorf("Expected Object %s, got %s", mockResponse.Object, response.Object)
	}
	if !response.Deleted {
		t.Error("expected deletion to be confirmed from object and ID")
	}
}

func TestActivateOrganizationCertificates(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	active := true
	mockResponse := CertificateActivationResponse{
		Object: "organization.certificate.activation",
		Data:   []Certificate{{ID: "cert_123", Active: &active}, {ID: "cert_456", Active: &active}},
	}

	// Register mock response
	h.mockResponse("POST", OrganizationCertificateActivateEndpoint, 200, mockResponse)

	// Make the API call
	response, err := h.client.ActivateOrganizationCertificates([]string{"cert_123", "cert_456"})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(response.Data) != 2 || response.Data[0].ID != "cert_123" || response.Data[1].ID != "cert_456" {
		t.Fatalf("unexpected activated certificates: %#v", response.Data)
	}
	for _, certificate := range response.Data {
		if certificate.Active == nil || !*certificate.Active {
			t.Errorf("certificate %s active = %v, want true", certificate.ID, certificate.Active)
		}
	}
}

func TestDeactivateOrganizationCertificates(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	active := false
	mockResponse := CertificateActivationResponse{
		Object: "organization.certificate.deactivation",
		Data:   []Certificate{{ID: "cert_123", Active: &active}, {ID: "cert_456", Active: &active}},
	}

	// Register mock response
	h.mockResponse("POST", OrganizationCertificateDeactivateEndpoint, 200, mockResponse)

	// Make the API call
	response, err := h.client.DeactivateOrganizationCertificates([]string{"cert_123", "cert_456"})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(response.Data) != 2 || response.Data[0].ID != "cert_123" || response.Data[1].ID != "cert_456" {
		t.Fatalf("unexpected deactivated certificates: %#v", response.Data)
	}
	for _, certificate := range response.Data {
		if certificate.Active == nil || *certificate.Active {
			t.Errorf("certificate %s active = %v, want false", certificate.ID, certificate.Active)
		}
	}
}

func TestListProjectCertificates(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	// Mock response data
	now := time.Now()
	activeTrue := true
	mockCertificates := []Certificate{
		{
			Object:    "organization.project.certificate",
			ID:        "cert_123",
			Name:      "Test Certificate",
			Active:    &activeTrue,
			CreatedAt: UnixSeconds(now),
			CertificateDetails: CertificateDetails{
				ValidAt:   UnixSeconds(now),
				ExpiresAt: UnixSeconds(now.Add(365 * 24 * time.Hour)),
			},
		},
	}

	// Register mock response
	response := ListResponse[Certificate]{
		Object:  "list",
		Data:    mockCertificates,
		FirstID: "cert_123",
		LastID:  "cert_123",
		HasMore: false,
	}
	h.mockResponse("GET", "/organization/projects/proj_123/certificates", 200, response)

	// Make the API call
	certificates, err := h.client.ListProjectCertificates("proj_123", 10, "", "desc")
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
		return
	}
	if len(certificates.Data) != 1 {
		t.Errorf("Expected 1 certificate, got %d", len(certificates.Data))
		return
	}
	if mockCertificates[0].ID != certificates.Data[0].ID {
		t.Errorf("Expected ID %s, got %s", mockCertificates[0].ID, certificates.Data[0].ID)
	}
	if mockCertificates[0].Object != certificates.Data[0].Object {
		t.Errorf("Expected Object %s, got %s", mockCertificates[0].Object, certificates.Data[0].Object)
	}
}

func TestActivateProjectCertificates(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	active := true
	mockResponse := CertificateActivationResponse{
		Object: "organization.project.certificate.activation",
		Data:   []Certificate{{ID: "cert_123", Active: &active}, {ID: "cert_456", Active: &active}},
	}

	// Register mock response
	h.mockResponse("POST", "/organization/projects/proj_123/certificates/activate", 200, mockResponse)

	// Make the API call
	response, err := h.client.ActivateProjectCertificates("proj_123", []string{"cert_123", "cert_456"})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(response.Data) != 2 || response.Data[0].ID != "cert_123" || response.Data[1].ID != "cert_456" {
		t.Fatalf("unexpected activated certificates: %#v", response.Data)
	}
	for _, certificate := range response.Data {
		if certificate.Active == nil || !*certificate.Active {
			t.Errorf("certificate %s active = %v, want true", certificate.ID, certificate.Active)
		}
	}
}

func TestDeactivateProjectCertificates(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	active := false
	mockResponse := CertificateActivationResponse{
		Object: "organization.project.certificate.deactivation",
		Data:   []Certificate{{ID: "cert_123", Active: &active}, {ID: "cert_456", Active: &active}},
	}

	// Register mock response
	h.mockResponse("POST", "/organization/projects/proj_123/certificates/deactivate", 200, mockResponse)

	// Make the API call
	response, err := h.client.DeactivateProjectCertificates("proj_123", []string{"cert_123", "cert_456"})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(response.Data) != 2 || response.Data[0].ID != "cert_123" || response.Data[1].ID != "cert_456" {
		t.Fatalf("unexpected deactivated certificates: %#v", response.Data)
	}
	for _, certificate := range response.Data {
		if certificate.Active == nil || *certificate.Active {
			t.Errorf("certificate %s active = %v, want false", certificate.ID, certificate.Active)
		}
	}
}
