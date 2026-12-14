package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

type usageBucket[T any] = struct {
	Object    string `json:"object"`
	StartTime int64  `json:"start_time"`
	EndTime   int64  `json:"end_time"`
	Results   []T    `json:"results"`
}

type usageWriter struct{ *bufio.Writer }

// Flush returns the first error recorded by the buffered writer.
func (w usageWriter) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

func renderUsage[T any, B ~usageBucket[T], R ~usagePage[B]](
	w io.Writer,
	response *R,
	format string,
	verbose bool,
	title string,
	writeResult func(usageWriter, T),
) error {
	page := usagePage[B](*response)

	switch format {
	case "json":
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(response)
	case "jsonl":
		encoder := json.NewEncoder(w)
		if verbose {
			meta := struct {
				Total    int    `json:"total"`
				HasMore  bool   `json:"has_more"`
				NextPage string `json:"next_page"`
			}{Total: len(page.Data), HasMore: page.HasMore, NextPage: page.NextPage}
			if err := encoder.Encode(meta); err != nil {
				return err
			}
		}

		for _, rawBucket := range page.Data {
			bucket := usageBucket[T](rawBucket)
			bucketInfo := struct {
				StartTime int64 `json:"start_time"`
				EndTime   int64 `json:"end_time"`
				Results   int   `json:"result_count"`
			}{StartTime: bucket.StartTime, EndTime: bucket.EndTime, Results: len(bucket.Results)}
			if err := encoder.Encode(bucketInfo); err != nil {
				return err
			}
			for _, result := range bucket.Results {
				if err := encoder.Encode(result); err != nil {
					return err
				}
			}
		}
		return nil
	case "pretty":
		output := usageWriter{bufio.NewWriter(w)}
		if verbose {
			output.printf("=== %s ===\nTotal buckets: %d\nHas more: %v\nNext page: %s\n\n",
				title, len(page.Data), page.HasMore, page.NextPage)
		}
		total := 0
		for _, raw := range page.Data {
			total += len(usageBucket[T](raw).Results)
		}
		output.printf("Total records: %d\nHas more: %v\n\n", total, page.HasMore)
		for _, raw := range page.Data {
			bucket := usageBucket[T](raw)
			output.printf("=== Time Bucket ===\nStart time: %s\nEnd time:   %s\nResults:    %d\n\n",
				time.Unix(bucket.StartTime, 0).Format(time.RFC3339),
				time.Unix(bucket.EndTime, 0).Format(time.RFC3339), len(bucket.Results))
			for _, result := range bucket.Results {
				output.printf("--- Usage Record ---\n")
				writeResult(output, result)
				if err := output.WriteByte('\n'); err != nil {
					return err
				}
			}
		}
		return output.Flush()
	default:
		return fmt.Errorf("unknown output format: %s", format)
	}
}
