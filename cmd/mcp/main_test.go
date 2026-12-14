package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMCPBinaryInitializesOverStdioAndExitsOnEOF(t *testing.T) {
	buildCtx, cancelBuild := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelBuild()
	binary := filepath.Join(t.TempDir(), "mcp-server")
	build := exec.CommandContext(buildCtx, "go", "build", "-o", binary, ".")
	build.Env = withoutOpenAIAPIKey(os.Environ())
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build MCP binary: %v\n%s", err, output)
	}

	runCtx, cancelRun := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelRun()
	server := exec.CommandContext(runCtx, binary)
	server.Env = withoutOpenAIAPIKey(os.Environ())
	server.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"smoke-test","version":"1"}}}` + "\n")
	var stdout, stderr bytes.Buffer
	server.Stdout = &stdout
	server.Stderr = &stderr
	if err := server.Run(); err != nil {
		if runCtx.Err() != nil {
			t.Fatalf("MCP server did not exit after EOF within timeout: %v; stderr: %s", runCtx.Err(), stderr.String())
		}
		t.Fatalf("run MCP server: %v; stderr: %s", err, stderr.String())
	}
	response := stdout.String()
	if !strings.Contains(response, `"id":1`) || !strings.Contains(response, `"result"`) || !strings.Contains(response, `"protocolVersion"`) {
		t.Fatalf("expected initialize response, got stdout %q; stderr %q", response, stderr.String())
	}
}

func withoutOpenAIAPIKey(env []string) []string {
	filtered := make([]string, 0, len(env))
	for _, value := range env {
		if !strings.HasPrefix(value, "OPENAI_API_KEY=") {
			filtered = append(filtered, value)
		}
	}
	return filtered
}
