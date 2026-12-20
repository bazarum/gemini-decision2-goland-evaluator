package decision

import (
	"context"

	"github.com/juantomas/decision-evaluator/internal/config"
)

type typeSafe struct {
	provider config.Provider
}

// NewTypeSafe creates the adapter for the TypeSafe SystemOne API.
func NewTypeSafe(provider config.Provider) Provider {
	return &typeSafe{provider: provider}
}

func (*typeSafe) Decide(context.Context, string, Request) (Response, error) {
	panic("no implementado")
}
