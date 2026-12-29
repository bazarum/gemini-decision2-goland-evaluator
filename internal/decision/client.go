package decision

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Target is a model resolved from the catalog, ready to call.
type Target struct {
	Name     string // catalog key ("jev")
	Provider string // provider key ("typesafe")
	Model    string // id at the provider ("jev-1.14.0")
	Impl     Provider
	Timeout  time.Duration
	Retries  int
}

// Attempt records each try, to measure the fallback.
type Attempt struct {
	Model   string        `json:"model"`
	Try     int           `json:"try"`
	Class   Class         `json:"class,omitempty"` // empty if it answered
	Error   string        `json:"error,omitempty"`
	Latency time.Duration `json:"latency"`
}

// Result is the final response plus the attempt trace.
type Result struct {
	Response Response  `json:"response"`
	Attempts []Attempt `json:"attempts"`
}

// FellBack reports whether a model other than the first in the list answered.
func (r Result) FellBack(first string) bool { return r.Response.Model != first }

// Backoff computes the wait before retry n (from 1). Replaceable in tests.
type Backoff func(try int, retryAfter time.Duration) time.Duration

// DefaultBackoff uses retry-after if present; otherwise 500ms, 1s, 2s... capped at 10s.
func DefaultBackoff(try int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return retryAfter
	}
	if try > 5 {
		return 10 * time.Second
	}
	return 500 * time.Millisecond << (try - 1)
}

// Chain applies a simple fallback over an ordered list of models:
//
//  1. Try the first model. If it answers, done.
//  2. rate_limit, overloaded or network errors: retry on the same model up to
//     Retries times with backoff; once exhausted, move to the next model.
//  3. context or model_missing errors: move to the next model without retrying.
//  4. invalid, auth or safety errors: stop; another model would not fix it.
//  5. If the list runs out: ErrAllFailed with the trace.
//
// The response comes from a single model: it answers every question.
// The local/cloud policy is already enforced by catalog validation.
type Chain struct {
	Targets []Target
	Backoff Backoff
}

func (c Chain) Decide(ctx context.Context, req Request) (Result, error) {
	if len(c.Targets) == 0 {
		return Result{}, fmt.Errorf("decision: empty model list")
	}
	backoff := c.Backoff
	if backoff == nil {
		backoff = DefaultBackoff
	}
	var res Result
	var lastErr error
	for _, t := range c.Targets {
		for try := 0; try <= t.Retries; try++ {
			if try > 0 {
				var de *Error
				var ra time.Duration
				if errors.As(lastErr, &de) {
					ra = de.RetryAfter
				}
				select {
				case <-ctx.Done():
					return res, ctx.Err()
				case <-time.After(backoff(try, ra)):
				}
			}
			if err := ctx.Err(); err != nil {
				return res, err
			}
			resp, err := call(ctx, t, req)
			a := Attempt{Model: t.Name, Try: try, Latency: resp.Latency}
			if err == nil {
				res.Attempts = append(res.Attempts, a)
				resp.Model, resp.Provider = t.Name, t.Provider
				res.Response = resp
				return res, nil
			}
			cls := ClassOf(err)
			a.Class, a.Error = cls, err.Error()
			res.Attempts = append(res.Attempts, a)
			lastErr = err
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			if !cls.fallsThrough() {
				return res, err // invalid, auth, safety: no model switch
			}
			if !cls.retryable() {
				break // context, model_missing: next model
			}
		}
	}
	return res, fmt.Errorf("%w: %w", ErrAllFailed, lastErr)
}

func call(ctx context.Context, t Target, req Request) (Response, error) {
	if t.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, t.Timeout)
		defer cancel()
	}
	start := time.Now()
	resp, err := t.Impl.Decide(ctx, t.Model, req)
	resp.Latency = time.Since(start)
	if err == nil {
		err = ctx.Err()
	}
	return resp, err
}
