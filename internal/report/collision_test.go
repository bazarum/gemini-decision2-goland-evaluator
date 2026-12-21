package report_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/juantomas/decision-evaluator/internal/report"
)

func TestReportCollisionPreservesArtifacts(t *testing.T) {
	in := metricsInput()
	in.Evaluation.Run.OutputDir = t.TempDir()
	const timestamp = "20261220-120000"
	dir := filepath.Join(in.Evaluation.Run.OutputDir, in.Evaluation.Run.Name, timestamp)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	originals := map[string][]byte{
		"answers.jsonl": []byte("{\"item_id\":\"original\"}\n"),
		"summary.json":  []byte("{\"answered\":123}\n"),
		"report.md":     []byte("# Original report\n"),
	}
	for name, data := range originals {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := report.Write(dir, in); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("report.Write returned %v, want a collision error", err)
	}
	for name, want := range originals {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s changed after collision: got %q, want %q", name, got, want)
		}
	}
}
