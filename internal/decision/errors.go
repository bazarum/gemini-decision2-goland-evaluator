package decision

import (
	"errors"
	"fmt"
	"time"
)

// Class classifies an error by what to do about it, not by provider.
type Class string

const (
	ClassInvalid      Class = "invalid"       // malformed request: no retry, no model switch
	ClassAuth         Class = "auth"          // missing or rejected credentials: stop the chain
	ClassSafety       Class = "safety"        // safety block (Google): no retry
	ClassContext      Class = "context"       // does not fit: next model
	ClassModelMissing Class = "model_missing" // e.g. Ollama 404 for a model not pulled: next model
	ClassRateLimit    Class = "rate_limit"    // 429: retry, then next model
	ClassOverloaded   Class = "overloaded"    // 529/5xx: retry, then next model
	ClassNetwork      Class = "network"       // timeout, connection refused: retry, then next model
)

// Error is the error returned by adapters.
type Error struct {
	Class      Class
	Status     int           // HTTP status, if any
	Code       string        // error code from the body, if any
	RetryAfter time.Duration // retry-after header, if any
	Err        error
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("decision: %s", e.Class)
	if e.Status != 0 {
		msg += fmt.Sprintf(" (HTTP %d)", e.Status)
	}
	if e.Code != "" {
		msg += " " + e.Code
	}
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// ClassOf returns an error's class; an unclassified error counts as network.
func ClassOf(err error) Class {
	var de *Error
	if errors.As(err, &de) {
		return de.Class
	}
	return ClassNetwork
}

// retryable: retried on the same model.
func (c Class) retryable() bool {
	return c == ClassRateLimit || c == ClassOverloaded || c == ClassNetwork
}

// fallsThrough: exhausted or impossible on this model, try the next one.
func (c Class) fallsThrough() bool {
	return c.retryable() || c == ClassContext || c == ClassModelMissing
}

// ErrAllFailed is returned when no model in the list answered.
var ErrAllFailed = errors.New("decision: no model in the list answered")
