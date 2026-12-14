package openaiorgs

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jarcoal/httpmock"
)

func TestAdminAPIKeyExpirySerialization(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantExpiry  string
		wantPresent bool
	}{
		{name: "missing", input: `{"id":"key_1"}`},
		{name: "null", input: `{"id":"key_1","expires_at":null}`},
		{name: "epoch", input: `{"id":"key_1","expires_at":0}`, wantExpiry: "0", wantPresent: true},
		{name: "nonzero", input: `{"id":"key_1","expires_at":1700000000}`, wantExpiry: "1700000000", wantPresent: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var key AdminAPIKey
			if err := json.Unmarshal([]byte(tt.input), &key); err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(key)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &fields); err != nil {
				t.Fatal(err)
			}
			expiry, present := fields["expires_at"]
			if present != tt.wantPresent {
				t.Fatalf("expires_at present = %t, want %t in %s", present, tt.wantPresent, encoded)
			}
			if present && string(expiry) != tt.wantExpiry {
				t.Errorf("expires_at = %s, want %s", expiry, tt.wantExpiry)
			}
			if string(fields["id"]) != `"key_1"` {
				t.Errorf("unrelated id field changed: %s", fields["id"])
			}
		})
	}
}

func TestAdminAPIKeyExpiryRejectsInvalidValue(t *testing.T) {
	var key AdminAPIKey
	if err := json.Unmarshal([]byte(`{"expires_at":"not-a-timestamp"}`), &key); err == nil {
		t.Fatal("expected invalid expiry to fail")
	}
}

func TestAdminAPIKeySecretIsNotSerialized(t *testing.T) {
	var key AdminAPIKey
	if err := json.Unmarshal([]byte(`{"id":"key_1","value":"synthetic-secret"}`), &key); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(key)
	if err != nil {
		t.Fatal(err)
	}
	for _, rendered := range []string{
		string(encoded), key.String(), fmt.Sprintf("%v", key), fmt.Sprintf("%+v", key),
		fmt.Sprintf("%v", &key), fmt.Sprintf("%+v", &key), fmt.Sprintf("%#v", key),
	} {
		if strings.Contains(rendered, "synthetic-secret") {
			t.Fatalf("one-time secret was disclosed: %s", rendered)
		}
	}
	if key.Value != "synthetic-secret" {
		t.Fatalf("UnmarshalJSON lost one-time value: %q", key.Value)
	}
}

func TestOneTimeKeysRejectInvalidValueTypes(t *testing.T) {
	for _, target := range []any{&AdminAPIKey{}, &ProjectServiceAccountAPIKey{}} {
		if err := json.Unmarshal([]byte(`{"id":"key_1","value":123}`), target); err == nil {
			t.Errorf("%T accepted a non-string secret", target)
		}
	}
}

func TestListAdminAPIKeys(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	// Keep this as raw wire JSON so response marshaling cannot hide or alter secret fields.
	response := json.RawMessage(`{"object":"list","data":[{"object":"api_key","id":"key_123","name":"Test API Key","redacted_value":"sk-****","created_at":1700000000,"last_used_at":1699996400,"scopes":["organization.read","organization.write"]}],"first_id":"key_123","last_id":"key_123","has_more":false}`)
	h.mockResponse("GET", AdminAPIKeysEndpoint, 200, response)

	// Make the API call
	apiKeys, err := h.client.ListAdminAPIKeys(10, "")
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
		return
	}
	if len(apiKeys.Data) != 1 {
		t.Errorf("Expected 1 API key, got %d", len(apiKeys.Data))
		return
	}
	if apiKeys.Data[0].ID != "key_123" {
		t.Errorf("Expected ID key_123, got %s", apiKeys.Data[0].ID)
	}
	if apiKeys.Data[0].Name != "Test API Key" {
		t.Errorf("Expected Name Test API Key, got %s", apiKeys.Data[0].Name)
	}

	// Verify the request was made
	h.assertRequest("GET", AdminAPIKeysEndpoint, 1)
}

func TestCreateAdminAPIKey(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	const mockAPIKeyID = "key_123"
	h.mockResponse("POST", AdminAPIKeysEndpoint, 200, json.RawMessage(`{"object":"api_key","id":"key_123","name":"New API Key","redacted_value":"sk-****","value":"synthetic-admin-secret","created_at":1700000000,"last_used_at":1700000000,"scopes":["organization.read"]}`))

	// Make the API call
	apiKey, err := h.client.CreateAdminAPIKey("New API Key", nil)
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	if apiKey == nil {
		t.Error("Expected API key, got nil")
		return
	}
	if mockAPIKeyID != apiKey.ID {
		t.Errorf("Expected ID %s, got %s", mockAPIKeyID, apiKey.ID)
	}
	if apiKey.Name != "New API Key" {
		t.Errorf("Expected Name New API Key, got %s", apiKey.Name)
	}
	if apiKey.Value != "synthetic-admin-secret" {
		t.Errorf("Expected create-only value, got %q", apiKey.Value)
	}
	for _, rendered := range []string{fmt.Sprintf("%v", *apiKey), fmt.Sprintf("%+v", *apiKey), fmt.Sprintf("%v", apiKey), fmt.Sprintf("%+v", apiKey)} {
		if strings.Contains(rendered, apiKey.Value) {
			t.Errorf("admin key value leaked through formatting: %s", rendered)
		}
	}

	// Verify the request was made
	h.assertRequest("POST", AdminAPIKeysEndpoint, 1)
}

func TestCreateAdminAPIKeyValidatesExpiry(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()
	invalid := int64(31536001)
	if _, err := h.client.CreateAdminAPIKeyWithOptions("Too long", AdminAPIKeyCreateOptions{ExpiresInSeconds: &invalid}); err == nil {
		t.Fatal("expected out-of-range expiry to fail")
	}
	h.assertRequest("POST", AdminAPIKeysEndpoint, 0)
}

func TestCreateAdminAPIKeyRequestContract(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()
	var body string
	httpmock.RegisterResponder("POST", testBaseURL+AdminAPIKeysEndpoint, func(req *http.Request) (*http.Response, error) {
		data, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		body = string(data)
		return httpmock.NewJsonResponse(200, map[string]string{"id": "key_123", "name": "contract"})
	})
	expires := int64(3600)
	if _, err := h.client.CreateAdminAPIKeyWithOptions("contract", AdminAPIKeyCreateOptions{ExpiresInSeconds: &expires}); err != nil {
		t.Fatal(err)
	}
	if body != `{"expires_in_seconds":3600,"name":"contract"}` {
		t.Errorf("unexpected create body: %s", body)
	}
}

func TestCreateAdminAPIKeyRejectsScopes(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()
	if _, err := h.client.CreateAdminAPIKey("Scoped", []string{"organization.read"}); err == nil {
		t.Fatal("expected scopes to be rejected")
	}
	h.assertRequest("POST", AdminAPIKeysEndpoint, 0)
}

func TestRetrieveAdminAPIKey(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	apiKeyID := "key_123"
	h.mockResponse("GET", AdminAPIKeysEndpoint+"/"+apiKeyID, 200, json.RawMessage(`{"object":"api_key","id":"key_123","name":"Test API Key","redacted_value":"sk-****","created_at":1700000000,"last_used_at":1700000000,"scopes":["organization.read","organization.write"]}`))

	// Make the API call
	apiKey, err := h.client.RetrieveAdminAPIKey(apiKeyID)
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	if apiKey == nil {
		t.Error("Expected API key, got nil")
		return
	}
	if apiKey.ID != apiKeyID {
		t.Errorf("Expected ID %s, got %s", apiKeyID, apiKey.ID)
	}

	// Verify the request was made
	h.assertRequest("GET", AdminAPIKeysEndpoint+"/"+apiKeyID, 1)
}

func TestDeleteAdminAPIKey(t *testing.T) {
	h := newTestHelper(t)
	defer h.cleanup()

	apiKeyID := "key_123"
	h.mockResponse("DELETE", AdminAPIKeysEndpoint+"/"+apiKeyID, 204, nil)

	// Make the API call
	err := h.client.DeleteAdminAPIKey(apiKeyID)
	// Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Verify the request was made
	h.assertRequest("DELETE", AdminAPIKeysEndpoint+"/"+apiKeyID, 1)
}
