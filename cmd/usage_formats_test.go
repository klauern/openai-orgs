package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestUsageCommandsPrettyAndJSONL(t *testing.T) {
	checks := map[string]struct{ field, value, pretty string }{
		"completions": {"input_tokens", "11", "Input tokens"}, "embeddings": {"input_tokens", "11", "Input tokens"},
		"moderations": {"input_tokens", "11", "Input tokens"}, "images": {"images", "2", "Images"},
		"audio-speeches": {"characters", "17", "Characters"}, "audio-transcriptions": {"seconds", "19", "Seconds"},
		"vector-stores": {"usage_bytes", "23", "Usage bytes"}, "code-interpreter": {"num_sessions", "3", "Number of sessions"},
		"costs": {"amount.value", "1.25", "Amount"},
	}
	for _, tc := range usageActionCases {
		check := checks[tc.name]
		t.Run(tc.name, func(t *testing.T) {
			for _, format := range []string{"pretty", "jsonl"} {
				t.Run(format, func(t *testing.T) {
					h := newCmdTestHelper(t)
					defer h.cleanup()
					h.mockResponse(http.MethodGet, tc.endpoint, http.StatusOK, usageFormatResponse(tc.name))
					output := captureOutput(func() {
						if err := h.runCmd(UsageCommand(), []string{"usage", tc.name, "--start-date", "2024-01-01T00:00:00Z", "--output", format, "--verbose"}); err != nil {
							t.Fatalf("runCmd: %v", err)
						}
					})
					h.assertRequest(http.MethodGet, tc.endpoint, 1)
					if format == "pretty" {
						for _, want := range []string{"Total buckets: 1", "Total records: 1", check.pretty, check.value, "proj_usage"} {
							if !strings.Contains(output, want) {
								t.Errorf("pretty output missing %q: %s", want, output)
							}
						}
					} else if err := assertUsageJSONL(output, check.field, check.value); err != nil {
						t.Error(err)
					}
				})
			}
		})
	}
}

func assertUsageJSONL(output, field, value string) error {
	var records []map[string]any
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		var record map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			return err
		}
		records = append(records, record)
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if len(records) != 3 || records[0]["total"] != float64(1) || records[1]["start_time"] != float64(1704067200) {
		return fmt.Errorf("unexpected metadata/bucket JSONL records: %#v", records)
	}
	result := records[2]
	got := result[field]
	if parent, child, ok := strings.Cut(field, "."); ok {
		nested, ok := result[parent].(map[string]any)
		if !ok {
			return fmt.Errorf("missing JSONL object %s: %#v", parent, result)
		}
		got = nested[child]
	}
	if fmt.Sprint(got) != value || result["project_id"] != "proj_usage" {
		return fmt.Errorf("unexpected result JSONL record: %#v", result)
	}
	return nil
}

func usageFormatResponse(name string) map[string]any {
	result := map[string]any{"object": "organization.usage.result", "project_id": "proj_usage"}
	switch name {
	case "completions", "embeddings", "moderations", "images", "audio-speeches", "audio-transcriptions":
		result["user_id"], result["api_key_id"] = "user_usage", "key_usage"
	}
	switch name {
	case "completions":
		result["input_tokens"], result["output_tokens"], result["input_cached_tokens"], result["num_model_requests"], result["model"] = 11, 7, 2, 1, "gpt-4o-mini"
	case "embeddings", "moderations":
		result["input_tokens"], result["num_model_requests"], result["model"] = 11, 1, "text-embedding-3-small"
	case "images":
		result["images"], result["num_model_requests"], result["size"], result["source"], result["model"] = 2, 1, "1024x1024", "generation", "gpt-image-1"
	case "audio-speeches":
		result["characters"], result["num_model_requests"], result["model"] = 17, 1, "tts-1"
	case "audio-transcriptions":
		result["seconds"], result["num_model_requests"], result["model"] = 19, 1, "whisper-1"
	case "vector-stores":
		result["usage_bytes"] = 23
	case "code-interpreter":
		result["num_sessions"] = 3
	case "costs":
		result["amount"], result["line_item"] = map[string]any{"value": 1.25, "currency": "USD"}, map[string]any{"name": "Vector storage"}
	}
	return map[string]any{"object": "page", "data": []any{map[string]any{
		"object": "bucket", "start_time": 1704067200, "end_time": 1704067260, "results": []any{result},
	}}, "has_more": false, "next_page": ""}
}
