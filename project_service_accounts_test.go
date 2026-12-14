package openaiorgs

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestListProjectServiceAccounts(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	// Use raw wire JSON so mock response encoding cannot omit one-time secret fields.
	response := json.RawMessage(`{"object":"list","data":[{"object":"project_service_account","id":"service_account_123","name":"Test Service Account","role":"admin","created_at":1700000000}],"first_id":"service_account_123","last_id":"service_account_123","has_more":false}`)
	h.mockResponse("GET", "/organization/projects/proj_123/service_accounts", 200, response)

	// Make the API call
	accounts, err := h.client.ListProjectServiceAccounts("proj_123", 10, "")
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
		return
	}
	if len(accounts.Data) != 1 {
		t.Errorf("Expected 1 service account, got %d", len(accounts.Data))
		return
	}
	if accounts.Data[0].ID != "service_account_123" {
		t.Errorf("Expected ID service_account_123, got %s", accounts.Data[0].ID)
	}
	if accounts.Data[0].Name != "Test Service Account" {
		t.Errorf("Expected Name Test Service Account, got %s", accounts.Data[0].Name)
	}

	// Verify the request was made
	h.assertRequest("GET", "/organization/projects/proj_123/service_accounts", 1)
}

func TestCreateProjectServiceAccount(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	const serviceSecret = "sk-api-key-123"
	h.mockResponse("POST", "/organization/projects/proj_123/service_accounts", 200, json.RawMessage(`{"object":"project_service_account","id":"service_account_123","name":"New Service Account","role":"admin","created_at":1700000000,"api_key":{"object":"project_service_account_api_key","value":"sk-api-key-123","name":null,"created_at":1700000000,"id":"api_key_123"}}`))

	// Make the API call
	account, err := h.client.CreateProjectServiceAccount("proj_123", "New Service Account")
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	if account == nil {
		t.Error("Expected service account, got nil")
		return
	}
	if account.ID != "service_account_123" {
		t.Errorf("Expected ID service_account_123, got %s", account.ID)
	}
	if account.Name != "New Service Account" {
		t.Errorf("Expected Name New Service Account, got %s", account.Name)
	}
	if account.APIKey == nil || account.APIKey.Value != serviceSecret {
		t.Fatalf("service account key value not readable after creation: %#v", account.APIKey)
	}
	for _, rendered := range []string{
		account.APIKey.String(), fmt.Sprintf("%v", *account.APIKey), fmt.Sprintf("%+v", *account.APIKey),
		fmt.Sprintf("%v", account.APIKey), fmt.Sprintf("%+v", account.APIKey), fmt.Sprintf("%#v", *account.APIKey),
	} {
		if strings.Contains(rendered, serviceSecret) {
			t.Errorf("service account key value leaked through formatting: %s", rendered)
		}
	}
	encoded, err := json.Marshal(account)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), serviceSecret) {
		t.Errorf("service account key value leaked through JSON: %s", encoded)
	}

	// Verify the request was made
	h.assertRequest("POST", "/organization/projects/proj_123/service_accounts", 1)
}

func TestRetrieveProjectServiceAccount(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	accountID := "service_account_123"
	h.mockResponse("GET", "/organization/projects/proj_123/service_accounts/"+accountID, 200, json.RawMessage(`{"object":"project_service_account","id":"service_account_123","name":"Test Service Account","role":"admin","created_at":1700000000}`))

	// Make the API call
	account, err := h.client.RetrieveProjectServiceAccount("proj_123", accountID)
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	if account == nil {
		t.Error("Expected service account, got nil")
		return
	}
	if account.ID != accountID {
		t.Errorf("Expected ID %s, got %s", accountID, account.ID)
	}

	// Verify the request was made
	h.assertRequest("GET", "/organization/projects/proj_123/service_accounts/"+accountID, 1)
}

func TestDeleteProjectServiceAccount(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	accountID := "service_account_123"
	h.mockResponse("DELETE", "/organization/projects/proj_123/service_accounts/"+accountID, 204, nil)

	// Make the API call
	err := h.client.DeleteProjectServiceAccount("proj_123", accountID)
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Verify the request was made
	h.assertRequest("DELETE", "/organization/projects/proj_123/service_accounts/"+accountID, 1)
}
