package openaiorgs

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
)

// DefaultBaseURL is the default endpoint for the OpenAI Organizations API.
const DefaultBaseURL = "https://api.openai.com/v1"

// Compile-time check that *Client satisfies the OpenAIOrgsClient interface.
var _ OpenAIOrgsClient = (*Client)(nil)

// Client represents an OpenAI Organizations API client.
// It handles authentication, request retries, and provides methods for interacting with the API.
// By default, GET and HEAD requests are retried up to 20 times after 429 or 5xx
// responses or transport errors. Non-idempotent methods are never retried. Retries
// use exponential backoff starting at 5 seconds and capped at 5 minutes. The
// underlying HTTP client's timeout applies to each attempt; a request context, when
// set, can bound the total operation including retry waits.
type Client struct {
	// client is the underlying HTTP client used for making requests.
	client *resty.Client
	// BaseURL is the base endpoint for API requests.
	BaseURL string
}

// withLowRateLimits configures conservative, bounded retries for safe HTTP methods.
func withLowRateLimits(client *resty.Client) *resty.Client {
	return client.
		SetRetryCount(20).
		SetRetryWaitTime(5 * time.Second).
		SetRetryMaxWaitTime(5 * time.Minute).
		AddRetryCondition(func(response *resty.Response, err error) bool {
			if response == nil || response.Request == nil {
				return false
			}
			method := response.Request.Method
			if method != http.MethodGet && method != http.MethodHead {
				return false
			}
			if err != nil && response.RawResponse == nil {
				_, isCertificateVerificationError := errors.AsType[*tls.CertificateVerificationError](err)
				return !isCertificateVerificationError
			}
			return response.StatusCode() >= 500 || response.StatusCode() == http.StatusTooManyRequests
		})
}

// NewClient creates a new OpenAI Organizations API client.
// It configures the client with the provided base URL and authentication token.
// If baseURL is empty, DefaultBaseURL is used.
func NewClient(baseURL, token string) *Client {
	client := resty.New()
	client = withLowRateLimits(client)

	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	client.SetBaseURL(baseURL)
	client.SetAuthToken(token)
	client.SetHeader("Content-Type", "application/json")

	return &Client{
		client:  client,
		BaseURL: baseURL,
	}
}

// SetRetryCount sets the maximum number of retries for the underlying HTTP client.
// Setting count to 0 disables retries. The default is 20 retries for safe GET/HEAD
// requests on 429, 5xx, and transport errors. Other methods are not retried.
func (c *Client) SetRetryCount(count int) {
	c.client.SetRetryCount(count)
}

// SetRequestContext binds every HTTP attempt made by this client, including retries,
// to ctx. MCP handlers create a dedicated client per request before calling this.
func (c *Client) SetRequestContext(ctx context.Context) {
	c.client.OnBeforeRequest(func(_ *resty.Client, request *resty.Request) error {
		request.SetContext(ctx)
		return nil
	})
}

// GetHTTPClient returns the underlying *http.Client for use with httpmock
// or other HTTP-level testing tools.
func (c *Client) GetHTTPClient() *http.Client {
	return c.client.GetClient()
}

// apiError returns a safe error for an unsuccessful HTTP response. Response bodies
// are intentionally omitted because they may contain credentials or other secrets.
func apiError(resp *resty.Response) error {
	message := fmt.Sprintf("API request failed with status code %d", resp.StatusCode())
	if requestID := safeRequestID(resp.Header().Get("X-Request-ID")); requestID != "" {
		message += fmt.Sprintf(" (request ID: %s)", requestID)
	}
	return fmt.Errorf("%s", message)
}

// safeRequestID accepts only a short, printable identifier suitable for error output.
func safeRequestID(requestID string) string {
	if !strings.HasPrefix(requestID, "req_") || len(requestID) > 128 {
		return ""
	}
	for _, char := range requestID {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || char == '-' || char == '_' {
			continue
		}
		return ""
	}
	return requestID
}

// GetSingle makes a GET request to retrieve a single resource of type T.
// It retries transport errors and, with the client's configured retry policy, 429
// and 5xx responses. The HTTP client timeout applies per attempt; a request context
// can bound the operation including retries.
// It handles JSON unmarshaling and error wrapping.
// Returns a pointer to the resource and any error encountered.
func GetSingle[T any](client *resty.Client, endpoint string) (*T, error) {
	resp, err := client.R().
		ExpectContentType("application/json").
		Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("error making GET request: %w", err)
	}

	if resp.IsError() {
		return nil, apiError(resp)
	}

	var result T
	err = json.Unmarshal(resp.Body(), &result)
	if err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %w", err)
	}

	return &result, nil
}

// Get makes a GET request to retrieve a list of resources of type T.
// It retries transport errors and, with the client's configured retry policy, 429
// and 5xx responses. The HTTP client timeout applies per attempt; a request context
// can bound the operation including retries.
// It supports query parameters and handles pagination through the ListResponse type.
// Returns a pointer to the ListResponse containing the resources and any error encountered.
func Get[T any](client *resty.Client, endpoint string, queryParams map[string]string) (*ListResponse[T], error) {
	resp, err := client.R().
		SetQueryParams(queryParams).
		ExpectContentType("application/json").
		Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("error making GET request: %w", err)
	}

	if resp.IsError() {
		return nil, apiError(resp)
	}

	var listResp ListResponse[T]
	err = json.Unmarshal(resp.Body(), &listResp)
	if err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %w", err)
	}

	return &listResp, nil
}

// Post makes a POST request to create a new resource of type T.
// It handles JSON marshaling of the request body and unmarshaling of the response.
// Returns a pointer to the created resource and any error encountered.
func Post[T any](client *resty.Client, endpoint string, body any) (*T, error) {
	resp, err := client.R().
		SetBody(body).
		ExpectContentType("application/json").
		Post(endpoint)
	if err != nil {
		return nil, fmt.Errorf("error making POST request: %w", err)
	}

	if resp.IsError() {
		return nil, apiError(resp)
	}

	var result T
	err = json.Unmarshal(resp.Body(), &result)
	if err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %w", err)
	}

	return &result, nil
}

// Delete makes a DELETE request to remove a resource.
// It returns an error if the request fails or returns a non-2xx status code.
func Delete(client *resty.Client, endpoint string) error {
	resp, err := client.R().Delete(endpoint)
	if err != nil {
		return fmt.Errorf("error making DELETE request: %w", err)
	}

	if resp.IsError() {
		return apiError(resp)
	}

	return nil
}
