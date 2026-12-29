// Package report computes metrics and builds the comparison between models.
package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/juantomas/decision-evaluator/internal/config"
	"github.com/juantomas/decision-evaluator/internal/dataset"
	"github.com/juantomas/decision-evaluator/internal/runner"
)

// Input contains the evaluation configuration, dataset items, and outcomes.
type Input struct {
	Evaluation config.Evaluation
	Decisions  *config.Decisions
	Items      []dataset.Item
	Outcomes   []runner.Outcome
}

// Write creates dir and writes answers.jsonl, summary.json, and report.md
// according to vault/spec/metrics.md. The files omit item contexts and API keys.
func Write(dir string, in Input) error {
	run, err := resolveRun(filepath.Base(filepath.Clean(dir)), in)
	if err != nil {
		return err
	}
	rows, err := answerRows(in, run)
	if err != nil {
		return err
	}
	summary := summarize(run, rows)

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeArtifacts(dir, []artifact{
		{"answers.jsonl", func(w io.Writer) error {
			encoder := json.NewEncoder(w)
			for _, row := range rows {
				if err := encoder.Encode(row); err != nil {
					return err
				}
			}
			return nil
		}},
		{"summary.json", func(w io.Writer) error {
			encoder := json.NewEncoder(w)
			encoder.SetIndent("", "  ")
			return encoder.Encode(summary)
		}},
		{"report.md", func(w io.Writer) error {
			_, err := io.WriteString(w, renderMarkdown(summary, in.Evaluation.Targets))
			return err
		}},
	})
}

type artifact struct {
	name  string
	write func(io.Writer) error
}

func writeArtifacts(dir string, artifacts []artifact) (err error) {
	files := make([]*os.File, 0, len(artifacts))
	defer func() {
		for _, f := range files {
			err = errors.Join(err, f.Close())
		}
		if err != nil {
			for _, f := range files {
				err = errors.Join(err, os.Remove(f.Name()))
			}
		}
	}()

	// Reserve every name before writing. Exclusive creation also protects
	// against another invocation choosing the same timestamp concurrently.
	for _, artifact := range artifacts {
		f, err := os.OpenFile(filepath.Join(dir, artifact.name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		files = append(files, f)
	}
	for i, artifact := range artifacts {
		if err := artifact.write(files[i]); err != nil {
			return fmt.Errorf("write %s: %w", files[i].Name(), err)
		}
	}
	return nil
}
