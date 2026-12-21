// Package runner runs the dataset against the configured models.
package runner

import (
	"context"
	"errors"
	"sync"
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
	if opts.Concurrency < 1 {
		return nil, errors.New("runner: concurrency must be at least one")
	}
	outcomes := make([]Outcome, len(targets)*len(items))
	slots := make(chan struct{}, min(opts.Concurrency, len(items)))
	var active sync.WaitGroup
	index := 0
dispatch:
	for _, target := range targets {
		if opts.Backoff != nil {
			target.Chain.Backoff = opts.Backoff
		}
		for _, item := range items {
			select {
			case <-ctx.Done():
				break dispatch
			case slots <- struct{}{}:
			}
			if ctx.Err() != nil {
				<-slots
				break dispatch
			}
			outcome := &outcomes[index]
			index++
			active.Go(func() {
				defer func() { <-slots }()
				*outcome = executePair(ctx, target, item, opts.Timeout)
			})
		}
		active.Wait()
	}
	active.Wait()
	return outcomes[:index], ctx.Err()
}

func executePair(ctx context.Context, target Target, item dataset.Item, timeout time.Duration) Outcome {
	start := time.Now()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	result, err := target.Chain.Decide(ctx, decision.Request{
		State: item.Context, Questions: []decision.Question{item.Question},
	})
	duration := time.Since(start)
	return Outcome{ItemID: item.ID, Target: target.Name, Result: result, Err: err, Duration: &duration}
}
