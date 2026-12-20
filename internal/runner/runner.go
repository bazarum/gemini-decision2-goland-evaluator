// Package runner runs the dataset against the configured models.
package runner

import (
	"context"
	"time"

	"github.com/juantomas/decision-evaluator/internal/dataset"
	"github.com/juantomas/decision-evaluator/internal/decision"
)

// Target pairs an evaluation target name with its ordered model chain.
type Target struct {
	Name  string
	Chain decision.Chain
}

// Options control item concurrency, timeouts, and retry backoff.
type Options struct {
	Concurrency int
	Timeout     time.Duration
	Backoff     decision.Backoff
}

// Outcome records the result for an item and target.
type Outcome struct {
	ItemID string
	Target string
	Result decision.Result
	Err    error
	// Duration is the total duration of the item × target pair, including all
	// chain attempts and waits between them. Nil means no measurement, and a
	// pointer to time.Duration(0) represents a measured duration of zero.
	Duration *time.Duration
}

// Execute runs at most opts.Concurrency items concurrently per target.
// opts.Timeout caps each item's time on a target, including retries and fallback.
// Execute uses Options.Backoff when provided and returns outcomes in input
// target order, then in input item order within each target.
func Execute(ctx context.Context, items []dataset.Item, targets []Target, opts Options) ([]Outcome, error) {
	panic("not implemented")
}
