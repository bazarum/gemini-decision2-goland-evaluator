package decision

import (
	"fmt"

	"github.com/juantomas/decision-evaluator/internal/config"
)

// TargetFromResolved creates a target with the adapter for the resolved model's API.
func TargetFromResolved(r config.Resolved) (Target, error) {
	var impl Provider
	switch r.Provider.API {
	case config.APITypeSafe:
		impl = newTypeSafe(r.Provider, r.Model.MaxInputTokens)
	case config.APIGoogle:
		impl = NewGoogle(r.Provider)
	default:
		return Target{}, fmt.Errorf("decision: unsupported api %q", r.Provider.API)
	}

	return Target{
		Name:     r.Name,
		Provider: r.ProviderName,
		Model:    r.Model.Model,
		Impl:     impl,
		Timeout:  r.Timeout,
		Retries:  r.Retries,
	}, nil
}
