package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"

	"github.com/klauern/openai-orgs/cmd"
	"github.com/urfave/cli/v3"
)

var Version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	app := &cli.Command{
		Name:    "openai-orgs",
		Usage:   "CLI for OpenAI Platform Management API",
		Version: Version,
		Commands: []*cli.Command{
			cmd.AdminAPIKeysCommand(),
			cmd.AuditLogsCommand(),
			cmd.CertificatesCommand(),
			cmd.InvitesCommand(),
			cmd.UsersCommand(),
			cmd.ProjectsCommand(),
			cmd.ProjectUsersCommand(),
			cmd.ProjectServiceAccountsCommand(),
			cmd.ProjectAPIKeysCommand(),
			cmd.ProjectRateLimitsCommand(),
			cmd.UsageCommand(),
		},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:   "output",
				Usage:  "Output format (default: pretty)",
				Value:  "pretty",
				Action: cmd.ValidateOutputFormat,
			},
			&cli.StringFlag{
				Name:     "api-key",
				Usage:    "OpenAI API key (can be set via OPENAI_API_KEY environment variable)",
				Sources:  cli.EnvVars("OPENAI_API_KEY"),
				Required: true,
				Action: func(_ context.Context, _ *cli.Command, value string) error {
					if strings.TrimSpace(value) == "" {
						return fmt.Errorf("a non-empty API key is required")
					}
					return nil
				},
			},
		},
	}

	if err := app.Run(ctx, os.Args); err != nil {
		log.Fatal(err)
	}
}
