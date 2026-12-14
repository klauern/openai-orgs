# openai-orgs

[![codecov](https://codecov.io/gh/klauern/openai-orgs/graph/badge.svg?token=7ENEG01SSU)](https://codecov.io/gh/klauern/openai-orgs)

`openai-orgs` provides a Go client, CLI and stdio MCP server for the [OpenAI Administration API](https://developers.openai.com/api/reference/overview/). Manage projects and their users, API keys, service accounts and rate limits. At the organization level, manage users, invites, admin keys and certificates, or inspect audit logs, usage and costs.

## Install

Building this checkout requires Go 1.26.0 or newer. Use a supported, patched toolchain; the release and regression workflows use Go 1.27.x. To install the latest **released** CLI:

```sh
go install github.com/klauern/openai-orgs/cmd/openai-orgs@latest
```

GitHub releases are built by GoReleaser for Linux, macOS, and Windows, and currently include the CLI binary only. To build/install the MCP server from source, use `go install github.com/klauern/openai-orgs/cmd/mcp@latest`; the MCP server is not a GoReleaser release artifact.

This README describes the current source tree. For unreleased features, run `go install ./cmd/openai-orgs` or `go install ./cmd/mcp` from this checkout. For development, [Task](https://taskfile.dev/) provides `task build`, `task mcp:build` and `task test`.

## Authentication and secret handling

Use an **organization Admin API key**, not a project key. Have your secret manager inject `OPENAI_API_KEY` into the process environment. For an interactive Bash session you can also enter it without echoing or saving it in shell history:

```bash
read -r -s -p 'OpenAI Admin API key: ' OPENAI_API_KEY
printf '\n'
export OPENAI_API_KEY
# Run the commands you need, then clear the variable:
unset OPENAI_API_KEY
```

`project-api-keys` manages project credentials. Creating a project service account also returns a one-time project credential.

Admin API keys and project service-account credentials are shown only once by the API. Use `--key-file PATH` on their `create` commands to write the secret to a new file (exclusive create, mode 0600 on Unix). Without it, the CLI warns that the secret won't be displayed; the key cannot later be recovered. Protect the destination directory and file. Unix mode bits are not a Windows ACL guarantee: set and verify restrictive Windows permissions separately. Don't pass secrets using `--api-key` on the command line.

## CLI usage

Use help to discover exact commands and flags without sending API requests:

```sh
openai-orgs --help
openai-orgs certificates --help
openai-orgs usage completions --help
```

Examples below are command shapes; run mutating commands only when intended:

```sh
openai-orgs projects list --limit 20
openai-orgs projects create --name "My project"
openai-orgs --output json project-api-keys list --project-id proj_example
openai-orgs invites create --email user@example.com --role member
openai-orgs usage completions --start-date 2025-01-01T00:00:00Z --end-date 2025-01-02T00:00:00Z --paginate --output jsonl
```

Most list commands take `--limit` and `--after` (the resource ID cursor) for manual pagination. Usage commands also take `--after` for their page cursor; use `--paginate` to fetch all usage pages. Usage requires RFC3339 `--start-date` and supports optional `--end-date` and repeatable `--project-id` filters.

**Output depends on the command.** For usage and audit logs, put `--output pretty|json|jsonl` (or `-o`) after the command. Project API key list/retrieve and project rate-limit list/modify honor the global `--output json` before the command; they don't emit JSON Lines. Other commands, including admin key management, print tables or status messages even when a global output flag is set.

### Certificates

Certificate upload is organization-level only and accepts PEM via a file or inline content (prefer the file form):

```sh
openai-orgs certificates org upload --name Example --content-file ./certificate.pem
openai-orgs certificates org list --limit 20
openai-orgs certificates project list --project-id proj_example
```

Pass exactly one of `--content-file` and `--content`. The service validates the PEM. Project commands can list, activate and deactivate certificates but cannot upload them. The CLI checks returned certificate IDs and active states for activation changes, and the deleted object and ID for deletion.

### Compatibility notes

- Admin key creation accepts a name and optional `--expires-in-seconds` (1–31536000). Unsupported scopes are rejected. Go callers can use `(*Client).CreateAdminAPIKeyWithOptions`; the older method still accepts empty scopes. In Go JSON output, unset or null admin-key expiry is omitted, while a valid Unix epoch expiry remains `0`.
- The client retries GET and HEAD on transient transport errors, HTTP 429 and 5xx responses (up to 20 retries with backoff). It does not retry mutations. If a connection drops, check the remote state before repeating a write.
- API errors no longer include raw response bodies. Use the HTTP status and request ID, when present, for support.

## MCP server

Run the source-installed `mcp` binary over stdio. Configure `OPENAI_API_KEY` in the host's secret store or environment, not in shared configuration. Only connect trusted clients: the server exposes operations that can change your organization.

Use `tools/list` to discover project, membership, invitation and usage tools. Use `resources/list` and `resources/templates/list` for snapshots including active projects, current members and usage. Subscriptions, update notifications, certificate management and admin-key operations aren't available over MCP. The service-account creation tool discards the one-time key; use the CLI with `--key-file` if you need it. See [package documentation](pkg/mcp/doc.go) or run `task mcp:dev` for the inspector.

## Contributing

See [AGENTS.md](AGENTS.md) for project-specific build, test, and contributor guidance. Tests use local mocks; verify CLI examples with `--help` when documentation changes and do not make live requests as part of documentation checks. Contributions are welcome via GitHub issues and pull requests.

## License

MIT; see [LICENSE](LICENSE).
