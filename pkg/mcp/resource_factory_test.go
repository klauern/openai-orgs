package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	openaiorgs "github.com/klauern/openai-orgs"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func TestStandaloneResourceRegistration(t *testing.T) {
	s := server.NewMCPServer("test", "1.0", server.WithResourceCapabilities(false, false))
	AddResources(s, t.Context())
	AddResourceTemplates(s)
	if s.ListResources()[uriPrefix+"active-projects"] == nil {
		t.Fatal("active projects not registered")
	}
	var result struct {
		Result struct{ ResourceTemplates []mcp.ResourceTemplate }
	}
	protocolResult(t, protocolRequest(t, s, t.Context(), 1, "resources/templates/list", nil), &result)
	if len(result.Result.ResourceTemplates) != 4 {
		t.Fatalf("expected four templates, got %d", len(result.Result.ResourceTemplates))
	}
}

func TestResourceFactoryBoundaries(t *testing.T) {
	ctx := withAuthToken(t.Context(), "test-token")
	client := openaiorgs.NewClient("https://example.invalid", "test-token")
	calls := 0
	factory := func(token string) *openaiorgs.Client {
		calls++
		if token != "test-token" {
			t.Fatal("factory received the wrong request identity")
		}
		return client
	}
	failure := errors.New("resource failed")
	read := createResourceHandlerWithFactory(func(_ context.Context, got *openaiorgs.Client, args map[string]any) (any, error) {
		if got != client || args["after"] != "cursor" {
			t.Fatal("static handler lost its scoped client or arguments")
		}
		return nil, failure
	}, "application/json", factory)
	req := mcp.ReadResourceRequest{Params: mcp.ReadResourceParams{URI: uriPrefix + "current-members", Arguments: map[string]any{"after": "cursor"}}}
	if _, err := read(t.Context(), req); !errors.Is(err, ErrNoAuthToken) || calls != 0 {
		t.Fatalf("unauthenticated read: err=%v calls=%d", err, calls)
	}
	if _, err := read(ctx, req); !errors.Is(err, failure) || calls != 1 {
		t.Fatalf("static read: err=%v calls=%d", err, calls)
	}

	template := createTemplateHandlerWithFactory(func(_ context.Context, got *openaiorgs.Client, uri *ResourceURI) (any, error) {
		if got != client || uri.ProjectID != "proj_1" {
			t.Fatal("template handler lost its scoped client or project")
		}
		return make(chan int), nil // Deliberately not JSON-encodable.
	}, "application/json", factory)
	req.Params.URI = uriPrefix + "usage/"
	if _, err := template(ctx, req); err == nil || calls != 1 {
		t.Fatalf("malformed URI reached factory: err=%v calls=%d", err, calls)
	}
	req.Params.URI = uriPrefix + "usage/proj_1"
	_, err := template(ctx, req)
	if _, ok := errors.AsType[*json.UnsupportedTypeError](err); !ok || calls != 2 {
		t.Fatalf("template read: err=%v calls=%d", err, calls)
	}
}
