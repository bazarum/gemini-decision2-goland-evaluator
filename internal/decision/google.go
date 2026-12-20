package decision

import (
	"context"

	"github.com/juantomas/decision-evaluator/internal/config"
)

type google struct {
	provider config.Provider
}

// NewGoogle creates the adapter for the Google Decisions API.
func NewGoogle(provider config.Provider) Provider {
	return &google{provider: provider}
}

func (*google) Decide(context.Context, string, Request) (Response, error) {
	panic("no implementado")
}
