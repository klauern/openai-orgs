package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	openaiorgs "github.com/klauern/openai-orgs"
	"github.com/urfave/cli/v3"
)

func UsageCommand() *cli.Command {
	return &cli.Command{
		Name:  "usage",
		Usage: "Access usage data for the organization",
		Commands: []*cli.Command{
			{
				Name:   "completions",
				Usage:  "Get completions usage data",
				Action: usageAction((*openaiorgs.Client).GetCompletionsUsage, outputCompletionsUsageResponse),
				Flags:  commonUsageFlags(),
			},
			{
				Name:   "embeddings",
				Usage:  "Get embeddings usage data",
				Action: usageAction((*openaiorgs.Client).GetEmbeddingsUsage, outputEmbeddingsUsageResponse),
				Flags:  commonUsageFlags(),
			},
			{
				Name:   "moderations",
				Usage:  "Get moderations usage data",
				Action: usageAction((*openaiorgs.Client).GetModerationsUsage, outputModerationsUsageResponse),
				Flags:  commonUsageFlags(),
			},
			{
				Name:   "images",
				Usage:  "Get image creation usage data",
				Action: usageAction((*openaiorgs.Client).GetImagesUsage, outputImagesUsageResponse),
				Flags:  commonUsageFlags(),
			},
			{
				Name:   "audio-speeches",
				Usage:  "Get audio speeches usage data",
				Action: usageAction((*openaiorgs.Client).GetAudioSpeechesUsage, outputAudioSpeechesUsageResponse),
				Flags:  commonUsageFlags(),
			},
			{
				Name:   "audio-transcriptions",
				Usage:  "Get audio transcriptions usage data",
				Action: usageAction((*openaiorgs.Client).GetAudioTranscriptionsUsage, outputAudioTranscriptionsUsageResponse),
				Flags:  commonUsageFlags(),
			},
			{
				Name:   "vector-stores",
				Usage:  "Get vector stores usage data",
				Action: usageAction((*openaiorgs.Client).GetVectorStoresUsage, outputVectorStoresUsageResponse),
				Flags:  commonUsageFlags(),
			},
			{
				Name:   "code-interpreter",
				Usage:  "Get code interpreter usage data",
				Action: usageAction((*openaiorgs.Client).GetCodeInterpreterUsage, outputCodeInterpreterUsageResponse),
				Flags:  commonUsageFlags(),
			},
			{
				Name:   "costs",
				Usage:  "Get costs usage data",
				Action: usageAction((*openaiorgs.Client).GetCostsUsage, outputCostsUsageResponse),
				Flags:  commonUsageFlags(),
			},
		},
	}
}

func commonUsageFlags() []cli.Flag {
	return []cli.Flag{
		limitFlag,
		afterFlag,
		&cli.StringFlag{
			Name:     "start-date",
			Usage:    "Start date for the query (RFC3339 format)",
			Required: true,
		},
		&cli.StringSliceFlag{
			Name:  "project-id",
			Usage: "Filter by project ID (repeatable)",
		},
		&cli.StringFlag{
			Name:  "end-date",
			Usage: "End date for the query (RFC3339 format)",
		},
		&cli.StringFlag{
			Name:    "output",
			Aliases: []string{"o"},
			Usage:   "Output format (pretty, json, jsonl)",
			Action:  ValidateOutputFormat,
			Value:   "pretty",
		},
		&cli.BoolFlag{
			Name:    "verbose",
			Aliases: []string{"v"},
			Usage:   "Show verbose output",
		},
		&cli.BoolFlag{
			Name:  "paginate",
			Usage: "Automatically paginate through all results",
		},
	}
}

func buildUsageQueryParams(cmd *cli.Command) (map[string]string, error) {
	params := make(map[string]string)

	if cmd.IsSet("limit") {
		params["limit"] = fmt.Sprintf("%d", cmd.Int("limit"))
	}
	if cmd.IsSet("after") {
		params["page"] = cmd.String("after")
	}

	start, err := time.Parse(time.RFC3339, cmd.String("start-date"))
	if err != nil {
		return nil, fmt.Errorf("invalid --start-date (expected RFC3339): %w", err)
	}
	params["start_time"] = fmt.Sprintf("%d", start.Unix())

	if cmd.IsSet("end-date") {
		end, err := time.Parse(time.RFC3339, cmd.String("end-date"))
		if err != nil {
			return nil, fmt.Errorf("invalid --end-date (expected RFC3339): %w", err)
		}
		if end.Unix() <= start.Unix() {
			return nil, fmt.Errorf("--end-date must be after --start-date")
		}
		params["end_time"] = fmt.Sprintf("%d", end.Unix())
	}

	if projectIDs := cmd.StringSlice("project-id"); len(projectIDs) > 0 {
		params["project_ids"] = strings.Join(projectIDs, ",")
	}

	return params, nil
}

func usageAction[B any, R ~usagePage[B]](
	fetch func(*openaiorgs.Client, map[string]string) (*R, error),
	output func(*R, string, bool) error,
) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		params, err := buildUsageQueryParams(cmd)
		if err != nil {
			return err
		}
		client := newClient(ctx, cmd)
		response, err := paginateUsage(params, cmd.Bool("paginate"), func(query map[string]string) (*R, error) {
			return fetch(client, query)
		})
		if err != nil {
			return wrapError("get "+strings.ReplaceAll(cmd.Name, "-", " ")+" usage", err)
		}
		return output(response, cmd.String("output"), cmd.Bool("verbose"))
	}
}

// The existing reports align optional labels to different column widths.
func writeUsageDimensions(out usageWriter, width int, projectID, userID, keyID, model string) {
	for _, field := range []struct{ label, value string }{
		{"Project ID:", projectID},
		{"User ID:", userID},
		{"API Key ID:", keyID},
		{"Model:", model},
	} {
		if field.value != "" {
			out.printf("%-*s%s\n", width, field.label, field.value)
		}
	}
}

func outputCompletionsUsageResponse(response *openaiorgs.CompletionsUsageResponse, format string, verbose bool) error {
	return renderUsage(os.Stdout, response, format, verbose, "Completions Usage Summary", writeCompletionsUsageResult)
}

func writeCompletionsUsageResult(out usageWriter, result openaiorgs.CompletionsUsageResult) {
	out.printf("Input tokens:        %d\n", result.InputTokens)
	out.printf("Output tokens:       %d\n", result.OutputTokens)
	out.printf("Cached input tokens: %d\n", result.InputCachedTokens)
	out.printf("Model requests:      %d\n", result.NumModelRequests)
	writeUsageDimensions(out, 20, result.ProjectID, result.UserID, result.APIKeyID, result.Model)
}

func outputEmbeddingsUsageResponse(response *openaiorgs.EmbeddingsUsageResponse, format string, verbose bool) error {
	return renderUsage(os.Stdout, response, format, verbose, "Embeddings Usage Summary", writeEmbeddingsUsageResult)
}

func writeEmbeddingsUsageResult(out usageWriter, result openaiorgs.EmbeddingsUsageResult) {
	out.printf("Input tokens:   %d\n", result.InputTokens)
	out.printf("Model requests: %d\n", result.NumModelRequests)
	writeUsageDimensions(out, 15, result.ProjectID, result.UserID, result.APIKeyID, result.Model)
}

func outputModerationsUsageResponse(response *openaiorgs.ModerationsUsageResponse, format string, verbose bool) error {
	return renderUsage(os.Stdout, response, format, verbose, "Moderations Usage Summary", writeModerationsUsageResult)
}

func writeModerationsUsageResult(out usageWriter, result openaiorgs.ModerationsUsageResult) {
	writeEmbeddingsUsageResult(out, openaiorgs.EmbeddingsUsageResult(result))
}

func outputImagesUsageResponse(response *openaiorgs.ImagesUsageResponse, format string, verbose bool) error {
	return renderUsage(os.Stdout, response, format, verbose, "Images Usage Summary", writeImagesUsageResult)
}

func writeImagesUsageResult(out usageWriter, result openaiorgs.ImagesUsageResult) {
	out.printf("Images:        %d\n", result.Images)
	out.printf("Model requests: %d\n", result.NumModelRequests)

	if result.Size != "" {
		out.printf("Size:          %s\n", result.Size)
	}
	if result.Source != "" {
		out.printf("Source:        %s\n", result.Source)
	}
	writeUsageDimensions(out, 15, result.ProjectID, result.UserID, result.APIKeyID, result.Model)
}

func outputAudioSpeechesUsageResponse(response *openaiorgs.AudioSpeechesUsageResponse, format string, verbose bool) error {
	return renderUsage(os.Stdout, response, format, verbose, "Audio Speeches Usage Summary", writeAudioSpeechesUsageResult)
}

func writeAudioSpeechesUsageResult(out usageWriter, result openaiorgs.AudioSpeechesUsageResult) {
	out.printf("Characters:     %d\n", result.Characters)
	out.printf("Model requests: %d\n", result.NumModelRequests)
	writeUsageDimensions(out, 16, result.ProjectID, result.UserID, result.APIKeyID, result.Model)
}

func outputAudioTranscriptionsUsageResponse(response *openaiorgs.AudioTranscriptionsUsageResponse, format string, verbose bool) error {
	return renderUsage(os.Stdout, response, format, verbose, "Audio Transcriptions Usage Summary", writeAudioTranscriptionsUsageResult)
}

func writeAudioTranscriptionsUsageResult(out usageWriter, result openaiorgs.AudioTranscriptionsUsageResult) {
	out.printf("Seconds:        %d\n", result.Seconds)
	out.printf("Model requests: %d\n", result.NumModelRequests)
	writeUsageDimensions(out, 16, result.ProjectID, result.UserID, result.APIKeyID, result.Model)
}

func outputVectorStoresUsageResponse(response *openaiorgs.VectorStoresUsageResponse, format string, verbose bool) error {
	return renderUsage(os.Stdout, response, format, verbose, "Vector Stores Usage Summary", writeVectorStoresUsageResult)
}

func writeVectorStoresUsageResult(out usageWriter, result openaiorgs.VectorStoresUsageResult) {
	out.printf("Usage bytes:  %d\n", result.UsageBytes)
	if result.ProjectID != "" {
		out.printf("Project ID:   %s\n", result.ProjectID)
	}
}

func outputCodeInterpreterUsageResponse(response *openaiorgs.CodeInterpreterUsageResponse, format string, verbose bool) error {
	return renderUsage(os.Stdout, response, format, verbose, "Code Interpreter Usage Summary", writeCodeInterpreterUsageResult)
}

func writeCodeInterpreterUsageResult(out usageWriter, result openaiorgs.CodeInterpreterUsageResult) {
	out.printf("Number of sessions: %d\n", result.NumSessions)
	if result.ProjectID != "" {
		out.printf("Project ID:         %s\n", result.ProjectID)
	}
}

func outputCostsUsageResponse(response *openaiorgs.CostsUsageResponse, format string, verbose bool) error {
	return renderUsage(os.Stdout, response, format, verbose, "Costs Usage Summary", writeCostsUsageResult)
}

func writeCostsUsageResult(out usageWriter, result openaiorgs.CostsUsageResult) {
	out.printf("Amount: %.2f %s\n", result.Amount.Value, result.Amount.Currency)
	if result.ProjectID != "" {
		out.printf("Project ID: %s\n", result.ProjectID)
	}
	if result.LineItem != nil {
		out.printf("Line item: %v\n", result.LineItem)
	}
}
