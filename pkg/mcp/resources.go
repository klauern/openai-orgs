package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	openaiorgs "github.com/klauern/openai-orgs"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Resource types and MIME types
const (
	ResourceTypeActiveProjects = "active-projects"
	ResourceTypeCurrentMembers = "current-members"
	ResourceTypeUsageDashboard = "usage-dashboard"

	MIMETypeProjectList    = "application/vnd.openai-orgs.project-list+json"
	MIMETypeMemberList     = "application/vnd.openai-orgs.member-list+json"
	MIMETypeUsageDashboard = "application/vnd.openai-orgs.usage+json"

	defaultPageSize = 20
	maxPageSize     = 100
)

// resourceHandler is a generic handler for resources
type resourceHandler func(ctx context.Context, client *openaiorgs.Client, params map[string]any) (any, error)

// AddResources adds static resource capabilities to the MCP server
func AddResources(s *server.MCPServer, ctx context.Context) {
	addResources(s, ctx, defaultClientFactory)
}

func addResources(s *server.MCPServer, _ context.Context, newClient clientFactory) {
	resources := []struct {
		uri      string
		name     string
		desc     string
		mimeType string
		handler  resourceHandler
	}{
		{
			uri:      "openai-orgs://active-projects",
			name:     "Active Projects",
			desc:     "Currently active projects in the organization",
			mimeType: MIMETypeProjectList,
			handler:  handleActiveProjects,
		},
		{
			uri:      "openai-orgs://current-members",
			name:     "Current Members",
			desc:     "Current organization members",
			mimeType: MIMETypeMemberList,
			handler:  handleCurrentMembers,
		},
		{
			uri:      "openai-orgs://usage-dashboard",
			name:     "Usage Dashboard",
			desc:     "Current usage statistics dashboard",
			mimeType: MIMETypeUsageDashboard,
			handler:  handleUsageDashboard,
		},
	}

	for _, r := range resources {
		resource := mcp.NewResource(
			r.uri,
			r.name,
			mcp.WithResourceDescription(r.desc),
			mcp.WithMIMEType(r.mimeType),
		)

		handler := createResourceHandlerWithFactory(r.handler, r.mimeType, newClient)
		s.AddResource(resource, handler)
	}
}

func createResourceHandlerWithFactory(h resourceHandler, mimeType string, newClient clientFactory) func(context.Context, mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	return func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		token, ok := ctx.Value(authToken{}).(string)
		if !ok || token == "" {
			return nil, ErrNoAuthToken
		}

		client := newClient(token)
		client.SetRequestContext(ctx)

		// Extract pagination and other parameters
		params := make(map[string]any)
		if len(request.Params.Arguments) > 0 {
			params = request.Params.Arguments
		}

		data, err := h(ctx, client, params)
		if err != nil {
			return nil, err
		}

		jsonData, err := json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal response data: %w", err)
		}

		contents := &mcp.TextResourceContents{
			URI:      request.Params.URI,
			MIMEType: mimeType,
			Text:     string(jsonData),
		}

		return []mcp.ResourceContents{contents}, nil
	}
}

// Individual handlers for each resource type
func handleActiveProjects(ctx context.Context, client *openaiorgs.Client, params map[string]any) (any, error) {
	limit, after := getPaginationFromParams(params)
	return client.ListProjects(limit, after, false)
}

func handleCurrentMembers(ctx context.Context, client *openaiorgs.Client, params map[string]any) (any, error) {
	limit, after := getPaginationFromParams(params)
	return client.ListUsers(limit, after)
}

func handleUsageDashboard(_ context.Context, client *openaiorgs.Client, _ map[string]any) (any, error) {
	return fetchUsageDashboard(client, "")
}

// fetchUsageDashboard retrieves the dashboard's usage categories, retaining partial
// results and returning an error when every category fails.
func fetchUsageDashboard(client *openaiorgs.Client, projectID string) (map[string]any, error) {
	startTime := time.Now().AddDate(0, -1, 0).Unix()
	params := map[string]string{"start_time": fmt.Sprintf("%d", startTime)}
	if projectID != "" {
		params["project_ids"] = projectID
	}

	usageData := make(map[string]any)
	var failures []string
	if completions, err := client.GetCompletionsUsage(params); err == nil {
		usageData["completions"] = completions
	} else {
		failures = append(failures, fmt.Sprintf("completions: %v", err))
	}
	if embeddings, err := client.GetEmbeddingsUsage(params); err == nil {
		usageData["embeddings"] = embeddings
	} else {
		failures = append(failures, fmt.Sprintf("embeddings: %v", err))
	}
	if images, err := client.GetImagesUsage(params); err == nil {
		usageData["images"] = images
	} else {
		failures = append(failures, fmt.Sprintf("images: %v", err))
	}

	if len(usageData) == 0 {
		return nil, fmt.Errorf("all usage dashboard requests failed: %s", strings.Join(failures, "; "))
	}
	if len(failures) > 0 {
		usageData["errors"] = failures
	}
	return usageData, nil
}

// Helper functions

func getPaginationFromParams(params map[string]any) (limit int, after string) {
	limit = defaultPageSize

	if pagination, ok := params["pagination"].(map[string]any); ok {
		if afterVal, ok := pagination["after"].(string); ok {
			after = afterVal
		}
		if limitVal, ok := pagination["limit"].(float64); ok {
			limit = int(limitVal)
		}
	}

	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}

	return limit, after
}
