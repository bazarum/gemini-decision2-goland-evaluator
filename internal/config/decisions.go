// Package config loads and validates the app's two TOML files:
// decisions.toml (providers, models and fallback lists) and
// evaluation.toml (which dataset runs against which models, and how it is scored).
package config

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"sort"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// Supported APIs: each one is an adapter in internal/decision.
const (
	APITypeSafe = "typesafe-systemone" // Jev, local Ollama (Nimble) and Ollama Cloud
	APIGoogle   = "google-decisions"   // Gemini Decision 2
)

type Decisions struct {
	Providers map[string]Provider `toml:"providers"`
	Models    map[string]Model    `toml:"models"`
	Fallback  map[string]List     `toml:"fallback"`
}

type Provider struct {
	API       string            `toml:"api"`
	BaseURL   string            `toml:"base_url"`
	APIKeyEnv string            `toml:"api_key_env"` // optional; never the key itself
	Timeout   string            `toml:"timeout"`     // "30s"; default 30s (60s if local)
	Retries   *int              `toml:"retries"`     // default 3 (1 if local)
	Local     bool              `toml:"local"`       // data never leaves our machines
	Headers   map[string]string `toml:"headers"`
}

type Model struct {
	Provider       string  `toml:"provider"`
	Model          string  `toml:"model"`
	MaxInputTokens int     `toml:"max_input_tokens"`
	PriceInputEUR  float64 `toml:"price_input_eur"`  // EUR per million input tokens
	PriceOutputEUR float64 `toml:"price_output_eur"` // EUR per million output tokens
}

type List struct {
	Models        []string `toml:"models"`
	LocalOnly     bool     `toml:"local_only"`  // all local; if it does not answer, fail
	AllowCloud    bool     `toml:"allow_cloud"` // required when mixing local and cloud
	MinConfidence float64  `toml:"min_confidence"`
}

// LoadDecisions reads and validates decisions.toml.
func LoadDecisions(path string) (*Decisions, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d Decisions
	if err := toml.NewDecoder(bytesReader(b)).DisallowUnknownFields().Decode(&d); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := d.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &d, nil
}

// Validate checks catalog consistency and returns every error at once.
func (d *Decisions) Validate() error {
	var errs []error
	for _, name := range sortedKeys(d.Providers) {
		p := d.Providers[name]
		if p.API != APITypeSafe && p.API != APIGoogle {
			errs = append(errs, fmt.Errorf("providers.%s: unsupported api %q", name, p.API))
		}
		if p.BaseURL == "" {
			errs = append(errs, fmt.Errorf("providers.%s: missing base_url", name))
		} else if base, err := url.Parse(p.BaseURL); err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
			errs = append(errs, fmt.Errorf("providers.%s: base_url must be an HTTP or HTTPS URL", name))
		}
		if p.Timeout != "" {
			if timeout, err := time.ParseDuration(p.Timeout); err != nil {
				errs = append(errs, fmt.Errorf("providers.%s: timeout: %w", name, err))
			} else if timeout < 0 {
				errs = append(errs, fmt.Errorf("providers.%s: timeout must be nonnegative", name))
			}
		}
		if p.Retries != nil && *p.Retries < 0 {
			errs = append(errs, fmt.Errorf("providers.%s: retries must be nonnegative", name))
		}
	}
	for _, name := range sortedKeys(d.Models) {
		m := d.Models[name]
		if _, ok := d.Providers[m.Provider]; !ok {
			errs = append(errs, fmt.Errorf("models.%s: unknown provider %q", name, m.Provider))
		}
		if m.Model == "" {
			errs = append(errs, fmt.Errorf("models.%s: missing model", name))
		}
		for _, price := range []float64{m.PriceInputEUR, m.PriceOutputEUR} {
			if math.IsNaN(price) || math.IsInf(price, 0) || price < 0 {
				errs = append(errs, fmt.Errorf("models.%s: prices must be finite and nonnegative", name))
				break
			}
		}
		if _, ok := d.Fallback[name]; ok {
			errs = append(errs, fmt.Errorf("models.%s: name clashes with a fallback list", name))
		}
	}
	for _, name := range sortedKeys(d.Fallback) {
		l := d.Fallback[name]
		if len(l.Models) == 0 {
			errs = append(errs, fmt.Errorf("fallback.%s: empty list", name))
		}
		if math.IsNaN(l.MinConfidence) || l.MinConfidence < 0 || l.MinConfidence > 1 {
			errs = append(errs, fmt.Errorf("fallback.%s: min_confidence outside 0..1", name))
		}
		var local, cloud int
		for _, m := range l.Models {
			mc, ok := d.Models[m]
			if !ok {
				errs = append(errs, fmt.Errorf("fallback.%s: unknown model %q", name, m))
				continue
			}
			if d.Providers[mc.Provider].Local {
				local++
			} else {
				cloud++
			}
		}
		if l.LocalOnly && cloud > 0 {
			errs = append(errs, fmt.Errorf("fallback.%s: local_only with %d cloud model(s)", name, cloud))
		}
		if !l.LocalOnly && local > 0 && cloud > 0 && !l.AllowCloud {
			errs = append(errs, fmt.Errorf("fallback.%s: mixes local and cloud without allow_cloud = true", name))
		}
	}
	return errors.Join(errs...)
}

// Resolved is a catalog model with defaults applied.
type Resolved struct {
	Name, ProviderName string
	Model              Model
	Provider           Provider
	Timeout            time.Duration
	Retries            int
}

// Resolve accepts a model name (no fallback) or a list name.
func (d *Decisions) Resolve(name string) ([]Resolved, error) {
	names := []string{name}
	if l, ok := d.Fallback[name]; ok {
		names = l.Models
	} else if _, ok := d.Models[name]; !ok {
		return nil, fmt.Errorf("%q is neither a model nor a list in decisions.toml", name)
	}
	out := make([]Resolved, 0, len(names))
	for _, n := range names {
		m := d.Models[n]
		p := d.Providers[m.Provider]
		r := Resolved{Name: n, ProviderName: m.Provider, Model: m, Provider: p, Timeout: 30 * time.Second, Retries: 3}
		if p.Local {
			r.Timeout, r.Retries = 60*time.Second, 1
		}
		if p.Timeout != "" {
			r.Timeout, _ = time.ParseDuration(p.Timeout) // already validated
		}
		if p.Retries != nil {
			r.Retries = *p.Retries
		}
		out = append(out, r)
	}
	return out, nil
}

// RequiresAPIKey reports whether the adapter requires an API key declaration.
func (p Provider) RequiresAPIKey() bool {
	return p.API == APIGoogle || !p.Local
}

// APIKey reads the key from the environment at call time. The error names the variable, never the value.
func (p Provider) APIKey() (string, error) {
	if p.APIKeyEnv == "" {
		return "", nil
	}
	v := os.Getenv(p.APIKeyEnv)
	if v == "" {
		return "", fmt.Errorf("missing environment variable %s", p.APIKeyEnv)
	}
	return v, nil
}

func sortedKeys[V any](m map[string]V) []string {
	k := make([]string, 0, len(m))
	for s := range m {
		k = append(k, s)
	}
	sort.Strings(k)
	return k
}
