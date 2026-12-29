// Package decision is the normalized contract for asking decision models
// (Jev, Gemini Decision 2, Nimble on Ollama...). Each API adapter translates
// to and from these types; the rest of the app does not know which provider
// is behind it.
package decision

import (
	"context"
	"time"
)

// Kind is the question kind, common to every provider.
type Kind string

const (
	KindNoul   Kind = "noul"   // does it hold? -> P(yes)
	KindChoice Kind = "choice" // which of these options? -> option + distribution
	KindScore  Kind = "score"  // where on the scale? -> fractional value + distribution
)

// Option is an option of a choice question. Declared order is preserved.
type Option struct {
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
}

// Question is a closed question. The model never sees the id.
type Question struct {
	ID           string   `json:"id"`
	Kind         Kind     `json:"kind"`
	Instructions string   `json:"instructions"`
	True         string   `json:"true,omitempty"`    // noul, optional criterion
	False        string   `json:"false,omitempty"`   // noul, optional criterion
	Options      []Option `json:"options,omitempty"` // choice
	Levels       []string `json:"levels,omitempty"`  // score, lowest to highest
}

// Request groups several questions about the same context into a single call.
// Questions is an ordered list: the same request always produces the same JSON.
type Request struct {
	State     any        `json:"state"`
	Questions []Question `json:"questions"`
}

// Answer is the normalized answer to one question.
type Answer struct {
	Kind               Kind               `json:"kind"`
	Noul               float64            `json:"noul,omitempty"`   // P(yes)
	Choice             string             `json:"choice,omitempty"` // winning option
	Score              float64            `json:"score,omitempty"`  // probability-weighted mean of the level index
	Probabilities      map[string]float64 `json:"probabilities"`    // full distribution
	Confidence         float64            `json:"confidence"`       // computed here, the same for every provider
	ProviderConfidence *float64           `json:"provider_confidence,omitempty"`
}

// Usage holds token counts and records unavailable counts separately from zero.
type Usage struct {
	InputTokens   int  `json:"input_tokens"`
	OutputTokens  int  `json:"output_tokens"`
	InputUnknown  bool `json:"-"`
	OutputUnknown bool `json:"-"`
}

func reportedUsage(input, output *int) Usage {
	var usage Usage
	usage.InputUnknown = input == nil || *input < 0
	usage.OutputUnknown = output == nil || *output < 0
	if !usage.InputUnknown {
		usage.InputTokens = *input
	}
	if !usage.OutputUnknown {
		usage.OutputTokens = *output
	}
	return usage
}

// Response is one model's answer to a whole Request.
type Response struct {
	Model         string            `json:"model"`          // catalog key, e.g. "jev"
	Provider      string            `json:"provider"`       // provider key
	ProviderModel string            `json:"provider_model"` // actual version, if the provider returns it
	Answers       map[string]Answer `json:"answers"`        // by question id
	Usage         Usage             `json:"usage"`
	Latency       time.Duration     `json:"latency"`
}

// Capabilities are a model's limits, validated before calling.
type Capabilities struct {
	MaxOptions     int
	MaxLevels      int
	MaxQuestions   int
	MaxInputTokens int
}

// Provider is implemented by each API adapter.
// model is the model id at the provider (e.g. "jev-1.14.0").
type Provider interface {
	Decide(ctx context.Context, model string, req Request) (Response, error)
}
