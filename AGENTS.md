# AGENTS.md

Guidance for coding agents working in this repository.

## Project scope

This Go CLI/API client covers a selected set of OpenAI Platform Administration API organization and project operations; it is not a promise of full API parity. The MCP server exposes a narrower subset than the CLI. Check the actual command tree (`cmd/openai-orgs/main.go`), MCP registrations, and current `--help` output before describing coverage.

The CLI authenticates with an organization Admin API key from `OPENAI_API_KEY`. This is not a project API key managed by `project-api-keys`. Keep credentials out of command-line arguments, inline configuration, logs, and tests; use synthetic values or environment injection in tests. One-time Admin API key and project service-account credentials can be saved with `--key-file`, which exclusively creates a new file with mode 0600 on Unix. Warn users to secure its parent directory; Unix mode bits do not guarantee Windows ACLs.

## Go and common checks

The module minimum is Go 1.26.0 (`go.mod`). Use a supported, patched Go toolchain for development. Use repository Taskfile targets where available:

- Build: `task build` or `go build -v ./...`
- Test: `task test` or `go test -v -coverprofile=coverage.out -timeout=120s -parallel=10 ./...`
- Lint: `task lint` or `golangci-lint run`
- Check formatting: `task fmt`; format only changed Go files with `go run mvdan.cc/gofumpt@v0.12.0 -w <file.go>`
- MCP build/test: `task mcp:build`, `task mcp:test`
- Install: `task install`; coverage: `task cover`; inspector: `task mcp:dev` (npm/npx).
- Focused tests: `go test -v ./... -run 'TestName'`.

- The standard test job checks the consumer minimum in `go.mod` and runs a read-only Go modernization check. Locally, run `GOTOOLCHAIN=local GOFLAGS=-mod=readonly go fix -diff ./...` with a Go 1.26 toolchain.
- Keep the toolchain aligned with the `go 1.26.0` directive in `go.mod`. A nonempty diff means Go has suggested source changes; review each suggestion for behavior and serialization changes before applying anything. Do not suppress suggestions. After any accepted edits, rerun the check and confirm it produces no diff.
- Release builds and the race/vulnerability workflow use the latest Go 1.27 patch. Update both workflows together when changing the release runtime.
- Regression checks run on relevant PRs, Monday at 08:23 UTC and on demand. They share one 15-minute Linux job to limit cost. The PR author or, for scheduled failures, the repository maintainer should reproduce with `go test -race ./...` and `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...`. Triage reachable findings privately before release. Do not require this path-filtered check on every PR.

The CLI is the GoReleaser release artifact for Linux, macOS, and Windows. MCP is installed/built from source (`go install ./cmd/mcp`, `task mcp:build`), not included in GoReleaser archives. The test suite uses mocks; don't make live OpenAI requests during verification.

When changing docs, verify example syntax with CLI `--help` only; that check must not invoke live API operations. Do not use actual credentials in examples.

## Architecture and implemented behavior

- Root package: generic HTTP client (`api_client.go`) and resource operations.
- `cmd/openai-orgs`: CLI entry point. Implement command groups and actions in `cmd/`.
- `cmd/mcp` and `pkg/mcp`: stdio MCP server, tools, and resources.
- `interfaces.go`: client interface for dependency injection. Keep it source-compatible; optional admin key expiry is on `*Client`.
- `types.go`: shared types and constants. Use `UnixSeconds` for timestamps.
- `api_client.go`: generic `Get[T]`, `GetSingle[T]` and `Post[T]`; `Delete` returns an error only.

Retry policy is restricted to safe GET/HEAD requests: up to 20 retries on transient transport errors, 429, and 5xx, with exponential backoff. Mutations are not retried automatically. Admin API key scopes are unsupported; do not add documentation or examples suggesting scopes can be assigned.

Certificate upload is organization-level (`certificates org upload`). Require exactly one input source; PEM validation is left to the API. Check returned IDs and active states for activation changes. Project certificate commands support list/activate/deactivate. MCP does not support resource subscriptions or update notifications.

Most lists use `--limit` and `--after`. For usage, `--after` carries a page cursor, `--paginate` follows pages, and `--start-date` must be RFC3339. Output support varies by handler; see README.md.

## Testing conventions

- Mock external HTTP interactions with `jarcoal/httpmock`; do not mock away the command action being tested.
- Use `newTestHelper(t)` from `helpers_test.go` for a preconfigured client with retries disabled, `mockResponse`, and `assertRequest`; cleanup is registered with `t.Cleanup` and can also be called explicitly.
- Test CLI behavior through its real command actions and mocked responses in `cmd/helpers_test.go`; cleanup is registered with `t.Cleanup` and can also be called explicitly.
- Do not use testify for test generation (repository convention).
- Keep exported Go declarations documented; use standard import grouping and Go error wrapping with operation context.

Run the smallest relevant test while iterating, then the appropriate package or full suite. Avoid global formatting changes for a focused documentation or code task.

## Key Dependencies

- `github.com/go-resty/resty/v2` - HTTP client with built-in retry logic
- `github.com/urfave/cli/v3` - Modern CLI framework
- `github.com/jarcoal/httpmock` - HTTP mocking for tests
- `go.uber.org/mock` - Mock code generation
- `github.com/mark3labs/mcp-go` - Model Context Protocol support

## MCP Architecture

The MCP server provides AI assistants with tools and resources for managing OpenAI organizations:
- [cmd/mcp/main.go](cmd/mcp/main.go) - Server entry point
- [pkg/mcp/server.go](pkg/mcp/server.go) - Server setup and registration
- [pkg/mcp/tools.go](pkg/mcp/tools.go) - Tool implementations with reflection-based parameter validation
- [pkg/mcp/resources.go](pkg/mcp/resources.go) - Static resource handlers
- [pkg/mcp/auth.go](pkg/mcp/auth.go) - Authentication handling
- [pkg/mcp/uri.go](pkg/mcp/uri.go) - URI parsing and routing
- [pkg/mcp/resource_templates.go](pkg/mcp/resource_templates.go) - Parameterized resource handlers
