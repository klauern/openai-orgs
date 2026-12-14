package mcp

import (
	"context"

	"github.com/mark3labs/mcp-go/server"
)

const (
	serverName   = "openai-orgs"
	version      = "0.0.1"
	instructions = `
	You are a helpful assistant that can help with OpenAI organization management, which includes managing projects, members, limits, and billing.
	`
)

func NewMCPServer(ctx context.Context) *server.MCPServer {
	return newMCPServer(ctx, defaultClientFactory)
}

func newMCPServer(ctx context.Context, newClient clientFactory) *server.MCPServer {
	mcpServer := server.NewMCPServer(
		serverName,
		version,
		server.WithInstructions(instructions),
		server.WithLogging(),
		server.WithToolCapabilities(true),
		server.WithResourceCapabilities(false, false),
	)

	addTools(mcpServer, newClient)
	addResources(mcpServer, ctx, newClient)
	addResourceTemplates(mcpServer, newClient)
	return mcpServer
}
