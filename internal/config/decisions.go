// Package config carga y valida los dos ficheros TOML de la app:
// decisions.toml (proveedores, modelos y listas de fallback) y
// evaluation.toml (qué dataset se ejecuta contra qué modelos y cómo se puntúa).
package config

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// APIs soportadas: cada una es un adaptador en internal/decision.
const (
	APITypeSafe = "typesafe-systemone" // Jev, Ollama local (Nimble) y Ollama Cloud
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
	APIKeyEnv string            `toml:"api_key_env"` // opcional; nunca la clave
	Timeout   string            `toml:"timeout"`     // "30s"; por defecto 30s (60s si local)
	Retries   *int              `toml:"retries"`     // por defecto 3 (1 si local)
	Local     bool              `toml:"local"`       // los datos no salen de nuestras máquinas
	Headers   map[string]string `toml:"headers"`
}

type Model struct {
	Provider       string  `toml:"provider"`
	Model          string  `toml:"model"`
	MaxInputTokens int     `toml:"max_input_tokens"`
	PriceInputEUR  float64 `toml:"price_input_eur"`  // € por millón de tokens de entrada
	PriceOutputEUR float64 `toml:"price_output_eur"` // € por millón de tokens de salida
}

type List struct {
	Models        []string `toml:"models"`
	LocalOnly     bool     `toml:"local_only"`  // todos locales; si no responde, falla
	AllowCloud    bool     `toml:"allow_cloud"` // obligatorio si mezcla local y nube
	MinConfidence float64  `toml:"min_confidence"`
}

// LoadDecisions lee y valida decisions.toml.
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

// Validate comprueba la coherencia del catálogo y devuelve todos los errores juntos.
func (d *Decisions) Validate() error {
	var errs []error
	for _, name := range sortedKeys(d.Providers) {
		p := d.Providers[name]
		if p.API != APITypeSafe && p.API != APIGoogle {
			errs = append(errs, fmt.Errorf("providers.%s: api %q no soportada", name, p.API))
		}
		if p.BaseURL == "" {
			errs = append(errs, fmt.Errorf("providers.%s: falta base_url", name))
		}
		if p.Timeout != "" {
			if _, err := time.ParseDuration(p.Timeout); err != nil {
				errs = append(errs, fmt.Errorf("providers.%s: timeout: %w", name, err))
			}
		}
	}
	for _, name := range sortedKeys(d.Models) {
		m := d.Models[name]
		if _, ok := d.Providers[m.Provider]; !ok {
			errs = append(errs, fmt.Errorf("models.%s: proveedor %q inexistente", name, m.Provider))
		}
		if m.Model == "" {
			errs = append(errs, fmt.Errorf("models.%s: falta model", name))
		}
		if _, ok := d.Fallback[name]; ok {
			errs = append(errs, fmt.Errorf("models.%s: el nombre coincide con una lista de fallback", name))
		}
	}
	for _, name := range sortedKeys(d.Fallback) {
		l := d.Fallback[name]
		if len(l.Models) == 0 {
			errs = append(errs, fmt.Errorf("fallback.%s: lista vacía", name))
		}
		if l.MinConfidence < 0 || l.MinConfidence > 1 {
			errs = append(errs, fmt.Errorf("fallback.%s: min_confidence fuera de 0..1", name))
		}
		var local, cloud int
		for _, m := range l.Models {
			mc, ok := d.Models[m]
			if !ok {
				errs = append(errs, fmt.Errorf("fallback.%s: modelo %q inexistente", name, m))
				continue
			}
			if d.Providers[mc.Provider].Local {
				local++
			} else {
				cloud++
			}
		}
		if l.LocalOnly && cloud > 0 {
			errs = append(errs, fmt.Errorf("fallback.%s: local_only con %d modelo(s) de nube", name, cloud))
		}
		if !l.LocalOnly && local > 0 && cloud > 0 && !l.AllowCloud {
			errs = append(errs, fmt.Errorf("fallback.%s: mezcla local y nube sin allow_cloud = true", name))
		}
	}
	return errors.Join(errs...)
}

// Resolved es un modelo del catálogo con los valores por defecto aplicados.
type Resolved struct {
	Name, ProviderName string
	Model              Model
	Provider           Provider
	Timeout            time.Duration
	Retries            int
}

// Resolve acepta el nombre de un modelo (sin fallback) o de una lista.
func (d *Decisions) Resolve(name string) ([]Resolved, error) {
	names := []string{name}
	if l, ok := d.Fallback[name]; ok {
		names = l.Models
	} else if _, ok := d.Models[name]; !ok {
		return nil, fmt.Errorf("%q no es un modelo ni una lista de decisions.toml", name)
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
			r.Timeout, _ = time.ParseDuration(p.Timeout) // ya validado
		}
		if p.Retries != nil {
			r.Retries = *p.Retries
		}
		out = append(out, r)
	}
	return out, nil
}

// APIKey lee la clave del entorno al llamar. El error nombra la variable, nunca el valor.
func (p Provider) APIKey() (string, error) {
	if p.APIKeyEnv == "" {
		return "", nil
	}
	v := os.Getenv(p.APIKeyEnv)
	if v == "" {
		return "", fmt.Errorf("falta la variable de entorno %s", p.APIKeyEnv)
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
