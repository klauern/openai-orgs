package openaiorgs

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/jarcoal/httpmock"
)

// Check the wire query, including escaping of opaque cursors, not just the responder URL.
func TestListCursorsAndFilters(t *testing.T) {
	const cursor = "page+two/3=&"
	for _, tc := range []struct {
		path, extra string
		call        func(*Client) error
	}{
		{"users", "", func(c *Client) error { _, err := c.ListUsers(7, cursor); return err }},
		{"invites", "", func(c *Client) error { _, err := c.ListInvites(7, cursor); return err }},
		{"admin_api_keys", "", func(c *Client) error { _, err := c.ListAdminAPIKeys(7, cursor); return err }},
		{"projects", "include_archived=true", func(c *Client) error { _, err := c.ListProjects(7, cursor, true); return err }},
		{"certificates", "order=asc", func(c *Client) error { _, err := c.ListOrganizationCertificates(7, cursor, "asc"); return err }},
		{"projects/p/certificates", "order=desc", func(c *Client) error { _, err := c.ListProjectCertificates("p", 7, cursor, "desc"); return err }},
		{"projects/p/users", "", func(c *Client) error { _, err := c.ListProjectUsers("p", 7, cursor); return err }},
		{"projects/p/api_keys", "", func(c *Client) error { _, err := c.ListProjectApiKeys("p", 7, cursor); return err }},
		{"projects/p/service_accounts", "", func(c *Client) error { _, err := c.ListProjectServiceAccounts("p", 7, cursor); return err }},
	} {
		t.Run(tc.path, func(t *testing.T) {
			h := newTestHelper(t)
			defer h.cleanup()
			want, err := url.ParseQuery(tc.extra)
			if err != nil {
				t.Fatal(err)
			}
			want.Set("limit", "7")
			want.Set("after", cursor)
			endpoint := testBaseURL + "/organization/" + tc.path
			httpmock.RegisterResponderWithQuery(http.MethodGet, endpoint, want, httpmock.NewStringResponder(200, `{"object":"list","data":[]}`))
			if err := tc.call(h.client); err != nil {
				t.Fatal(err)
			}
			if calls := httpmock.GetTotalCallCount(); calls != 1 {
				t.Errorf("expected exactly one page request, got %d", calls)
			}
		})
	}
}
