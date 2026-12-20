// Package report computes metrics and builds the comparison between models.
package report

import (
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
	panic("not implemented")
}
