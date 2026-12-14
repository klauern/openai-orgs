package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func protocolRequest(t *testing.T, s *server.MCPServer, ctx context.Context, id any, method string, params any) mcp.JSONRPCMessage {
	t.Helper()
	request := map[string]any{"jsonrpc": "2.0", "method": method}
	if id != nil {
		request["id"] = id
	}
	if params != nil {
		request["params"] = params
	}
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return s.HandleMessage(ctx, raw)
}

func protocolResult(t *testing.T, response mcp.JSONRPCMessage, target any) {
	t.Helper()
	if response == nil {
		t.Fatal("expected JSON-RPC response, got nil")
	}
	if _, ok := response.(mcp.JSONRPCError); ok {
		t.Fatalf("unexpected JSON-RPC error: %#v", response)
	}
	raw, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatalf("decode response %s: %v", raw, err)
	}
}

func TestMCPProtocolToolDiscoveryDeclaresRequiredInputs(t *testing.T) {
	s := server.NewMCPServer("test", "1.0", server.WithToolCapabilities(false))
	AddTools(s)

	response := protocolRequest(t, s, context.Background(), 1, "tools/list", map[string]any{})
	var result struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	protocolResult(t, response, &result)

	tools := make(map[string]map[string]any, len(result.Result.Tools))
	for _, tool := range result.Result.Tools {
		tools[tool.Name] = tool.InputSchema
	}
	for name, required := range map[string][]string{
		"retrieve_project_api_key":         {"projectId", "apiKeyId"},
		"retrieve_project_service_account": {"projectId", "serviceAccountId"},
		"delete_invite":                    {"inviteId"},
		"retrieve_invite":                  {"inviteId"},
		"retrieve_user":                    {"userId"},
		"create_invite":                    {"email", "role"},
		"delete_user":                      {"userId"},
		"modify_user_role":                 {"userId", "role"},
	} {
		t.Run(name, func(t *testing.T) {
			schema, found := tools[name]
			if !found {
				t.Fatalf("tool %q not advertised by tools/list", name)
			}
			properties, ok := schema["properties"].(map[string]any)
			if !ok {
				t.Fatalf("tool %q has no input properties: %#v", name, schema)
			}
			declared, _ := schema["required"].([]any)
			for _, field := range required {
				if _, ok := properties[field]; !ok {
					t.Errorf("tool %q does not advertise required input %q", name, field)
				}
				if !containsJSONValue(declared, field) {
					t.Errorf("tool %q does not mark input %q required: %v", name, field, declared)
				}
			}
		})
	}
}

func containsJSONValue(values []any, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestMCPProtocolResourceDiscoveryAndRead(t *testing.T) {
	s := server.NewMCPServer("test", "1.0", server.WithResourceCapabilities(false, false))
	const uri = "test://resource"
	s.AddResource(mcp.NewResource(uri, "Test resource"), func(_ context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		return []mcp.ResourceContents{&mcp.TextResourceContents{URI: req.Params.URI, MIMEType: "text/plain", Text: "protocol resource"}}, nil
	})

	list := protocolRequest(t, s, context.Background(), 1, "resources/list", map[string]any{})
	var listed struct {
		Result struct {
			Resources []struct {
				URI string `json:"uri"`
			} `json:"resources"`
		} `json:"result"`
	}
	protocolResult(t, list, &listed)
	if len(listed.Result.Resources) != 1 || listed.Result.Resources[0].URI != uri {
		t.Fatalf("resources/list returned %#v, want %q", listed.Result.Resources, uri)
	}

	read := protocolRequest(t, s, context.Background(), 2, "resources/read", map[string]any{"uri": uri})
	var contents struct {
		Result struct {
			Contents []struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			} `json:"contents"`
		} `json:"result"`
	}
	protocolResult(t, read, &contents)
	if len(contents.Result.Contents) != 1 || contents.Result.Contents[0].URI != uri || contents.Result.Contents[0].Text != "protocol resource" {
		t.Fatalf("resources/read returned %#v", contents.Result.Contents)
	}
}

func TestMCPProtocolResourceRequiresAuthToken(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := NewMCPServer(ctx)
	response := protocolRequest(t, s, context.Background(), 1, "resources/read", map[string]any{"uri": "openai-orgs://active-projects"})
	if response == nil {
		t.Fatal("expected an error response for an unauthenticated resource read")
	}
	errResponse, ok := response.(mcp.JSONRPCError)
	if !ok {
		t.Fatalf("expected JSON-RPC error, got %T (%#v)", response, response)
	}
	if errResponse.Error.Message == "" {
		t.Fatal("expected authentication error message")
	}
}

func TestMCPProtocolCancellationCancelsRegisteredToolHTTP(t *testing.T) {
	_, cleanup := newToolTestClient(t)
	defer cleanup()
	entered := make(chan struct{})
	httpmock.RegisterResponder("GET", "=~.*/organization/projects.*", func(request *http.Request) (*http.Response, error) {
		close(entered)
		<-request.Context().Done()
		return nil, request.Context().Err()
	})

	s, baseCtx := setupToolServer(t)
	ctx, cancel := context.WithCancel(baseCtx)
	request, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "list_projects", "arguments": map[string]any{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan mcp.JSONRPCMessage, 1)
	go func() { done <- s.HandleMessage(ctx, request) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("registered tool did not reach mocked HTTP request")
	}
	cancel()
	select {
	case response := <-done:
		if response == nil {
			t.Fatal("cancelled request returned no response")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("registered tool HTTP request did not observe cancellation")
	}
}

func TestMCPProtocolNotificationHasNoResponse(t *testing.T) {
	s := server.NewMCPServer("test", "1.0")
	response := protocolRequest(t, s, context.Background(), nil, "notifications/initialized", nil)
	if response != nil {
		t.Fatalf("notification unexpectedly produced a response: %#v", response)
	}
}

func TestMCPProtocolDoesNotAdvertiseResourceSubscriptions(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := NewMCPServer(ctx)
	response := protocolRequest(t, s, context.Background(), 1, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "test", "version": "1"},
	})
	var result struct {
		Result struct {
			Capabilities map[string]any `json:"capabilities"`
		} `json:"result"`
	}
	protocolResult(t, response, &result)
	resources, _ := result.Result.Capabilities["resources"].(map[string]any)
	for _, capability := range []string{"subscribe", "listChanged"} {
		if enabled, ok := resources[capability].(bool); ok && enabled {
			t.Errorf("resource capability %q is advertised as enabled", capability)
		}
	}
}

func TestParamSchemaStringSliceSchemaAndValidation(t *testing.T) {
	schema := ParamSchema{Fields: []ParamField{{Name: "projectIds", Type: reflect.Slice}}}
	property := schema.ToMCPParameterSchema()["properties"].(map[string]any)["projectIds"].(map[string]any)
	if property["type"] != "array" || property["items"].(map[string]string)["type"] != "string" {
		t.Fatalf("slice schema must declare an array of strings: %#v", property)
	}

	for _, tc := range []struct {
		name  string
		value any
		want  []string
		bad   bool
	}{
		{"string slice", []string{"p1", "p2"}, []string{"p1", "p2"}, false},
		{"MCP array", []any{"p1", "p2"}, []string{"p1", "p2"}, false},
		{"not an array", "p1", nil, true},
		{"non-string item", []any{"p1", 2}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := schema.ExtractAndValidate(mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{"projectIds": tc.value}}})
			if tc.bad {
				if err == nil {
					t.Fatal("expected string-array validation error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got["projectIds"], tc.want) {
				t.Fatalf("projectIds = %#v, want %#v", got["projectIds"], tc.want)
			}
		})
	}
}

func TestParamSchemaValidationHandlesNil(t *testing.T) {
	schema := ParamSchema{Fields: []ParamField{{Name: "required", Required: true, Type: reflect.String}}}
	for name, request := range map[string]mcp.CallToolRequest{
		"nil arguments": {},
		"nil value":     {Params: mcp.CallToolParams{Arguments: map[string]any{"required": nil}}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := schema.ExtractAndValidate(request); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	var nilSchema *ParamSchema
	if _, err := nilSchema.ExtractAndValidate(mcp.CallToolRequest{}); err == nil {
		t.Fatal("nil schema should return a validation error")
	}
}
