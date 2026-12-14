package cmd

import (
	"context"
	"fmt"
	"strings"
	"sync"

	openaiorgs "github.com/klauern/openai-orgs"
	"github.com/urfave/cli/v3"
)

// Constants should be grouped at the top.
const (
	DefaultBaseURL = openaiorgs.DefaultBaseURL

	// Common output formats.
	OutputFormatPretty = "pretty"
	OutputFormatJSON   = "json"
)

// Common flag definitions grouped together.
var (
	projectIDFlag = &cli.StringFlag{
		Name:     "project-id",
		Usage:    "ID of the project",
		Required: true,
	}

	idFlag = &cli.StringFlag{
		Name:     "id",
		Usage:    "Resource ID",
		Required: true,
	}

	limitFlag = &cli.IntFlag{
		Name:  "limit",
		Usage: "Limit the number of items returned",
	}

	afterFlag = &cli.StringFlag{
		Name:  "after",
		Usage: "Return items after this ID",
	}

	beforeFlag = &cli.StringFlag{
		Name:  "before",
		Usage: "Return results before this ID",
	}

	emailFlag = &cli.StringFlag{
		Name:     "email",
		Usage:    "Email address",
		Required: true,
	}

	roleFlag = &cli.StringFlag{
		Name:     "role",
		Usage:    "Role (e.g., owner, member)",
		Required: true,
	}

	nameFlag = &cli.StringFlag{
		Name:     "name",
		Usage:    "Resource name",
		Required: true,
	}

	ValidOutputFormats = map[string]bool{
		OutputFormatPretty: true,
		OutputFormatJSON:   true,
	}
)

// ValidateOutputFormat rejects invalid flags before an API request is made.
func ValidateOutputFormat(_ context.Context, _ *cli.Command, value string) error {
	switch value {
	case OutputFormatPretty, OutputFormatJSON, "jsonl":
		return nil
	default:
		return fmt.Errorf("invalid output format: %s (valid formats: pretty, json, jsonl)", value)
	}
}

// Interfaces and types grouped together.
type CommandProvider interface {
	Command() *cli.Command
	Subcommands() []*cli.Command
}

type TableData struct {
	Headers []string
	Rows    [][]string
}

// Base type and its methods grouped together.
type BaseCommand struct {
	Name     string
	Usage    string
	Commands []*cli.Command
}

func (b *BaseCommand) Command() *cli.Command {
	return &cli.Command{
		Name:     b.Name,
		Usage:    b.Usage,
		Commands: b.Commands,
	}
}

func (b *BaseCommand) Subcommands() []*cli.Command {
	return b.Commands
}

// clientFactory is the function signature used to construct API clients.
type clientFactory func(context.Context, *cli.Command) *openaiorgs.Client

// newClientFunc is guarded by newClientFuncMu so tests can override it
// from any goroutine (including parallel tests) without racing callers.
var (
	newClientFuncMu sync.RWMutex
	newClientFunc   clientFactory = defaultNewClient
)

func defaultNewClient(_ context.Context, cmd *cli.Command) *openaiorgs.Client {
	return openaiorgs.NewClient(openaiorgs.DefaultBaseURL, cmd.String("api-key"))
}

func newClient(ctx context.Context, cmd *cli.Command) *openaiorgs.Client {
	newClientFuncMu.RLock()
	fn := newClientFunc
	newClientFuncMu.RUnlock()
	client := fn(ctx, cmd)
	client.SetRequestContext(ctx)
	return client
}

// setNewClientFunc swaps in a test client factory. Test-only helper.
func setNewClientFunc(fn clientFactory) {
	newClientFuncMu.Lock()
	newClientFunc = fn
	newClientFuncMu.Unlock()
}

// resetNewClientFunc restores the production client factory. Test-only helper.
func resetNewClientFunc() {
	newClientFuncMu.Lock()
	newClientFunc = defaultNewClient
	newClientFuncMu.Unlock()
}

func printTableData(data TableData) {
	// Print headers
	fmt.Println(strings.Join(data.Headers, " | "))
	fmt.Println(strings.Repeat("-", len(strings.Join(data.Headers, " | "))))

	// Print rows
	for _, row := range data.Rows {
		fmt.Println(strings.Join(row, " | "))
	}
}

func wrapError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("failed to %s: %w", operation, err)
}
