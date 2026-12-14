package cmd

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

type failingUsageWriter struct {
	failAt int
	writes int
	err    error
}

func (w *failingUsageWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.writes == w.failAt {
		return 0, w.err
	}
	return len(p), nil
}

func TestRenderUsageJSONLOrderingAcrossBuckets(t *testing.T) {
	first := createTestCompletionsResult(1, 0, 1)
	first.Model = "first"
	last := createTestCompletionsResult(2, 0, 1)
	last.Model = "last"
	response := createTestCompletionsResponse(
		createTestCompletionsBucket(1, 2, first),
		createTestCompletionsBucket(3, 4),
		createTestCompletionsBucket(5, 6, last),
	)
	var output bytes.Buffer

	if err := renderUsage(&output, response, "jsonl", true, "Completions Usage Summary", writeCompletionsUsageResult); err != nil {
		t.Fatalf("renderUsage(jsonl) error = %v", err)
	}

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 6 {
		t.Fatalf("got %d JSONL lines, want metadata + two buckets/results + empty bucket: %q", len(lines), output.String())
	}
	for i, want := range []string{`"total":3`, `"start_time":1`, `"model":"first"`, `{"start_time":3,"end_time":4,"result_count":0}`, `"start_time":5`, `"model":"last"`} {
		// Metadata precedes buckets; each bucket is followed by its results.
		if !strings.Contains(lines[i], want) {
			t.Errorf("JSONL line %d = %q, want it to contain %q", i+1, lines[i], want)
		}
	}
}

func TestRenderUsageWriterErrors(t *testing.T) {
	result := createTestCompletionsResult(100, 50, 5)
	response := createTestCompletionsResponse(createTestCompletionsBucket(1700000000, 1700003600, result))
	sentinel := errors.New("usage writer failed")
	t.Run("pretty buffer fills before flush", func(t *testing.T) {
		result.Model = strings.Repeat("m", 8192)
		large := createTestCompletionsResponse(createTestCompletionsBucket(1, 2, result))
		w := &failingUsageWriter{failAt: 1, err: sentinel}
		if err := renderUsage(w, large, "pretty", false, "", writeCompletionsUsageResult); !errors.Is(err, sentinel) {
			t.Errorf("large pretty output error = %v, want %v", err, sentinel)
		}
	})

	tests := []struct {
		name   string
		format string
		failAt int
	}{
		{name: "json", format: "json", failAt: 1},
		{name: "pretty", format: "pretty", failAt: 1},
		{name: "jsonl metadata", format: "jsonl", failAt: 1},
		{name: "jsonl bucket", format: "jsonl", failAt: 2},
		{name: "jsonl result", format: "jsonl", failAt: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &failingUsageWriter{failAt: tt.failAt, err: sentinel}
			err := renderUsage(w, response, tt.format, true, "Completions Usage Summary", writeCompletionsUsageResult)
			if !errors.Is(err, sentinel) {
				t.Errorf("renderUsage(%q) error = %v, want %v", tt.format, err, sentinel)
			}
		})
	}
}
