package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestCLIProcess$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "CLI_TEST_PROCESS=1", "OPENAI_API_KEY=",
		"HTTPS_PROXY=http://127.0.0.1:1", "HTTP_PROXY=http://127.0.0.1:1", "NO_PROXY=",
		"https_proxy=http://127.0.0.1:1", "http_proxy=http://127.0.0.1:1", "no_proxy=")
	output, err := cmd.CombinedOutput()
	return string(output), err
}

// TestCLIProcess runs the real entry point without recompiling it per test case.
func TestCLIProcess(t *testing.T) {
	if os.Getenv("CLI_TEST_PROCESS") != "1" {
		return
	}
	os.Args = append([]string{"openai-orgs"}, os.Args[3:]...)
	main()
	os.Exit(0)
}

func TestCLIRegression(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantStatus int
		contains   string
	}{
		{name: "required api key value", args: []string{"--api-key"}, wantStatus: 1, contains: "api-key"},
		{name: "top-level help", args: []string{"--help"}, wantStatus: 0, contains: "CLI for OpenAI Platform Management API"},
		{name: "version without credentials", args: []string{"--version"}, wantStatus: 0, contains: "openai-orgs version " + Version},
		{name: "nested help alias", args: []string{"usage", "completions", "-h"}, wantStatus: 0, contains: "--project-id"},
		{name: "empty environment key", args: []string{"projects", "list"}, wantStatus: 1, contains: "non-empty API key"},
		{name: "blank explicit key", args: []string{"--api-key", " ", "projects", "list"}, wantStatus: 1, contains: "non-empty API key"},
		{name: "invalid command format", args: []string{"--api-key", "test-only", "audit-logs", "-o", "yaml"}, wantStatus: 1, contains: "invalid output format"},
		{name: "subcommand help without credentials", args: []string{"projects", "list", "--help"}, wantStatus: 0, contains: "List all projects"},
		{name: "global output option", args: []string{"--api-key", "test-only", "--output", "json", "projects", "list", "--help"}, wantStatus: 0, contains: "List all projects"},
		{name: "global output rejects invalid value", args: []string{"--api-key", "test-only", "--output", "yaml"}, wantStatus: 1, contains: "invalid output format"},
		{name: "per-command output option", args: []string{"--api-key", "test-only", "audit-logs", "--output", "json", "--help"}, wantStatus: 0, contains: "List audit logs"},
		{name: "per-command output alias", args: []string{"--api-key", "test-only", "audit-logs", "-o", "jsonl", "--help"}, wantStatus: 0, contains: "List audit logs"},
		{name: "per-command unknown option", args: []string{"--api-key", "test-only", "audit-logs", "--unknown"}, wantStatus: 1, contains: "unknown"},
		{name: "unknown option", args: []string{"--api-key", "test-only", "--not-a-flag"}, wantStatus: 1, contains: "not-a-flag"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, err := runCLI(t, tt.args...)
			if status := exitStatus(err); status != tt.wantStatus {
				t.Fatalf("exit status = %d, want %d; error = %v; output:\n%s", status, tt.wantStatus, err, output)
			}
			if !strings.Contains(output, tt.contains) {
				t.Fatalf("output does not contain %q:\n%s", tt.contains, output)
			}
		})
	}
}

func exitStatus(err error) int {
	if err == nil {
		return 0
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode()
	}
	return -1
}
