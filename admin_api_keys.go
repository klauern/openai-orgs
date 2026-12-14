package openaiorgs

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// AdminAPIKeysEndpoint is the base endpoint for organization API key operations.
const AdminAPIKeysEndpoint = "/organization/admin_api_keys"

// AdminAPIKey represents an organization-level API key with its associated metadata.
// These keys provide administrative access to organization resources and operations.
type AdminAPIKey struct {
	// Object identifies the type of this resource.
	Object string `json:"object"`
	// ID is the unique identifier for this API key.
	ID string `json:"id"`
	// Name is a human-readable identifier for the API key.
	Name string `json:"name"`
	// RedactedValue is a partially hidden version of the API key for display purposes.
	RedactedValue string `json:"redacted_value"`
	// CreatedAt is the timestamp when this API key was created.
	CreatedAt UnixSeconds `json:"created_at"`
	// LastUsedAt is the timestamp when this API key was last used.
	LastUsedAt UnixSeconds `json:"last_used_at"`
	// Scopes is retained for compatibility with historical responses; creation does not support scopes.
	Scopes []string `json:"scopes,omitempty"`
	// Value is returned only by the create endpoint and is never serialized.
	Value     string          `json:"-"`
	Owner     json.RawMessage `json:"owner,omitempty"`
	ExpiresAt UnixSeconds     `json:"expires_at,omitzero"`
}

// UnmarshalJSON captures a create-only secret while keeping it out of all marshaled output.
func (ak *AdminAPIKey) UnmarshalJSON(data []byte) error {
	type safeKey AdminAPIKey
	var decoded struct {
		*safeKey
		Value     string       `json:"value"`
		ExpiresAt *UnixSeconds `json:"expires_at"`
	}
	decoded.safeKey = (*safeKey)(ak)
	decoded.ExpiresAt = &ak.ExpiresAt
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if decoded.ExpiresAt == nil {
		ak.ExpiresAt = UnixSeconds{}
	}
	ak.Value = decoded.Value
	return nil
}

// ListAdminAPIKeys retrieves a paginated list of organization API keys.
//
// Parameters:
//   - limit: Maximum number of keys to return (0 for default)
//   - after: Pagination token for fetching next page (empty string for first page)
//
// Returns a ListResponse containing the API keys and pagination metadata.
// Returns an error if the API request fails.
func (c *Client) ListAdminAPIKeys(limit int, after string) (*ListResponse[AdminAPIKey], error) {
	queryParams := make(map[string]string)
	if limit > 0 {
		queryParams["limit"] = fmt.Sprintf("%d", limit)
	}
	if after != "" {
		queryParams["after"] = after
	}

	return Get[AdminAPIKey](c.client, AdminAPIKeysEndpoint, queryParams)
}

// AdminAPIKeyCreateOptions configures organization admin key creation on *Client.
// ExpiresInSeconds, when set, must be between 1 and 31536000. The legacy
// OpenAIOrgsClient interface remains unchanged for compatibility.
type AdminAPIKeyCreateOptions struct {
	ExpiresInSeconds *int64 `json:"expires_in_seconds,omitempty"`
}

// CreateAdminAPIKey preserves the legacy signature. Admin key scopes are unsupported.
func (c *Client) CreateAdminAPIKey(name string, scopes []string) (*AdminAPIKey, error) {
	if len(scopes) != 0 {
		return nil, errors.New("admin API key scopes are not supported")
	}
	return c.CreateAdminAPIKeyWithOptions(name, AdminAPIKeyCreateOptions{})
}

// CreateAdminAPIKeyWithOptions creates a key and returns its one-time value.
// This expiry-aware method is available on the concrete *Client; it does not
// change the legacy OpenAIOrgsClient interface. ExpiresInSeconds must be from
// 1 through 31536000 when specified.
func (c *Client) CreateAdminAPIKeyWithOptions(name string, options AdminAPIKeyCreateOptions) (*AdminAPIKey, error) {
	if options.ExpiresInSeconds != nil && (*options.ExpiresInSeconds < 1 || *options.ExpiresInSeconds > 31536000) {
		return nil, errors.New("expires_in_seconds must be between 1 and 31536000")
	}
	body := map[string]any{"name": name}
	if options.ExpiresInSeconds != nil {
		body["expires_in_seconds"] = *options.ExpiresInSeconds
	}
	return Post[AdminAPIKey](c.client, AdminAPIKeysEndpoint, body)
}

// RetrieveAdminAPIKey fetches details of a specific organization API key.
//
// Parameters:
//   - apiKeyID: The unique identifier of the API key to retrieve
//
// Returns the AdminAPIKey details or an error if retrieval fails.
func (c *Client) RetrieveAdminAPIKey(apiKeyID string) (*AdminAPIKey, error) {
	return GetSingle[AdminAPIKey](c.client, fmt.Sprintf("%s/%s", AdminAPIKeysEndpoint, apiKeyID))
}

// DeleteAdminAPIKey permanently removes an organization API key.
//
// Parameters:
//   - apiKeyID: The unique identifier of the API key to delete
//
// Returns an error if deletion fails or nil on success.
func (c *Client) DeleteAdminAPIKey(apiKeyID string) error {
	return Delete(c.client, fmt.Sprintf("%s/%s", AdminAPIKeysEndpoint, apiKeyID))
}

// String returns a human-readable string representation of the AdminAPIKey.
// It includes the key's ID, name, and a comma-separated list of scopes if any exist.
func (ak AdminAPIKey) String() string {
	scopeInfo := "no scopes"
	if len(ak.Scopes) > 0 {
		scopeInfo = fmt.Sprintf("scopes:%s", strings.Join(ak.Scopes, ","))
	}
	return fmt.Sprintf("AdminAPIKey{ID: %s, Name: %s, %s}",
		ak.ID, ak.Name, scopeInfo)
}

// GoString returns a safe representation for Go-syntax formatting.
func (ak AdminAPIKey) GoString() string {
	return ak.String()
}
