package mcp

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
	openaiorgs "github.com/klauern/openai-orgs"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestResourceTemplatesOverProtocol(t *testing.T) {
	client, cleanup := newToolTestClient(t)
	defer cleanup()
	s := newMCPServer(t.Context(), func(string) *openaiorgs.Client { return client })
	ctx := withAuthToken(t.Context(), "test-token")
	listed := protocolRequest(t, s, ctx, 1, "resources/templates/list", nil)
	var templates struct {
		Result struct {
			Templates []struct{ URITemplate string } `json:"resourceTemplates"`
		}
	}
	protocolResult(t, listed, &templates)
	advertised := make(map[string]bool)
	for _, template := range templates.Result.Templates {
		advertised[template.URITemplate] = true
	}

	read := func(uri string, dest any) {
		t.Helper()
		response := protocolRequest(t, s, ctx, 2, "resources/read", map[string]any{"uri": uri})
		var result struct {
			Result struct{ Contents []mcp.TextResourceContents }
		}
		protocolResult(t, response, &result)
		contents := result.Result.Contents
		if len(contents) != 1 || contents[0].URI != uri {
			t.Fatalf("unexpected resource for %s: %#v", uri, contents)
		}
		if err := json.Unmarshal([]byte(contents[0].Text), dest); err != nil {
			t.Fatalf("decode %s: %v", uri, err)
		}
	}

	base := client.BaseURL + "/organization/"
	for _, tc := range []struct{ template, uri, path, id string }{
		{"project/{id}", "project/proj_1", "projects/proj_1", "proj_1"},
		{"members/{id}", "members/user_1", "users/user_1", "user_1"},
		{"project/{id}/service-account/{serviceAccountID}", "project/proj_1/service-account/sa_1", "projects/proj_1/service_accounts/sa_1", "sa_1"},
	} {
		if !advertised[uriPrefix+tc.template] {
			t.Errorf("missing template %s", tc.template)
		}
		httpmock.RegisterResponder("GET", base+tc.path, httpmock.NewJsonResponderOrPanic(200, map[string]string{"id": tc.id}))
		var resource struct{ ID string }
		read(uriPrefix+tc.uri, &resource)
		if resource.ID != tc.id {
			t.Errorf("%s returned ID %q, want %q", tc.uri, resource.ID, tc.id)
		}
	}
	httpmock.RegisterResponder("GET", base+"users", httpmock.NewStringResponder(200, `{"data":[{"id":"user_1"}]}`))
	var members struct{ Data []struct{ ID string } }
	read(uriPrefix+"current-members", &members)
	if len(members.Data) != 1 || members.Data[0].ID != "user_1" {
		t.Errorf("unexpected members: %+v", members)
	}

	if !advertised[uriPrefix+"usage/{id}"] {
		t.Fatal("usage template not advertised")
	}
	categories := []string{"completions", "embeddings", "images"}
	before := time.Now().AddDate(0, -1, 0).Unix()
	for _, category := range categories {
		httpmock.RegisterResponder("GET", base+"usage/"+category, func(req *http.Request) (*http.Response, error) {
			q := req.URL.Query()
			if ids := q["project_ids[]"]; len(ids) != 1 || ids[0] != "proj_1" || q.Has("project_id") {
				t.Errorf("incorrect project filter: %v", q)
			}
			start, err := strconv.ParseInt(q.Get("start_time"), 10, 64)
			if err != nil || start < before || start > time.Now().AddDate(0, -1, 0).Unix() {
				t.Errorf("expected previous month's start time, got %v", q)
			}
			return httpmock.NewJsonResponse(200, map[string]any{"object": "page", "data": []any{}})
		})
	}
	var usage map[string]json.RawMessage
	read(uriPrefix+"usage/proj_1", &usage)
	for _, category := range categories {
		if usage[category] == nil {
			t.Errorf("missing %s in usage dashboard", category)
		}
	}
}

func TestResourceReadFailures(t *testing.T) {
	client, cleanup := newToolTestClient(t)
	defer cleanup()
	s := newMCPServer(t.Context(), func(string) *openaiorgs.Client { return client })
	for _, uri := range []string{"usage/proj_1", "current-members"} {
		resp := protocolRequest(t, s, t.Context(), 1, "resources/read", map[string]any{"uri": uriPrefix + uri})
		if _, ok := resp.(mcp.JSONRPCError); !ok || httpmock.GetTotalCallCount() != 0 {
			t.Fatalf("expected %s to fail before HTTP without credentials, got %#v", uri, resp)
		}
	}
	for _, category := range []string{"completions", "embeddings", "images"} {
		httpmock.RegisterResponder("GET", client.BaseURL+"/organization/usage/"+category, httpmock.NewStringResponder(403, "denied"))
	}
	ctx := withAuthToken(t.Context(), "test-token")
	resp := protocolRequest(t, s, ctx, 2, "resources/read", map[string]any{"uri": uriPrefix + "usage/proj_1"})
	failure, ok := resp.(mcp.JSONRPCError)
	if !ok || !strings.Contains(failure.Error.Message, "all usage dashboard requests failed") || httpmock.GetTotalCallCount() != 3 {
		t.Fatalf("expected errors from all three reports, got %#v", resp)
	}
}
