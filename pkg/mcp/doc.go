/*
Package mcp implements the Model Context Protocol (MCP) server for OpenAI organization management.
It exposes organization operations as tools and provides static and templated resources.

# Server configuration

NewMCPServer configures and returns an MCP server. The exported constructor signature accepts a
context for compatibility; resource reads use the request context. OpenAI API authentication is
provided through the auth token in the request context (or AuthFromEnvironment when wiring a
transport).

# Resources

Static resources:

	openai-orgs://active-projects    - Lists currently active projects
	openai-orgs://current-members    - Shows current organization members
	openai-orgs://usage-dashboard    - Displays usage statistics

Resource templates provide project, member, usage, and project service-account reads. Resource
subscriptions and update notifications are not supported; the server does not advertise those
capabilities or poll the OpenAI API in the background.

# Tools

Tools cover project and project-user management, project API keys and service accounts, users,
invites, and usage statistics. Tool input schemas describe the parameters required by each
handler and are available through the MCP tools/list method. Tool calls and resource reads require
a non-empty OpenAI API token in the request context.

# Testing

The package tests tool and resource discovery and calls through the MCP protocol, including
authentication, cancellation, and notification behavior. API interactions in tests use local
mocks; tests do not make live OpenAI API requests.
*/
package mcp
