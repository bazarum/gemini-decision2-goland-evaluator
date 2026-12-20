package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// Evaluation describe una ejecución: qué dataset, contra qué modelos o listas y cómo puntuar.
type Evaluation struct {
	Run     Run      `toml:"run"`
	Targets []string `toml:"targets"` // modelos o listas de decisions.toml
	Scoring Scoring  `toml:"scoring"`
}

type Run struct {
	Name        string `toml:"name"`
	Dataset     string `toml:"dataset"`
	OutputDir   string `toml:"output_dir"`
	Concurrency int    `toml:"concurrency"`
	Timeout     string `toml:"timeout"` // tope por ítem, fallback incluido
}

type Scoring struct {
	Thresholds     []float64 `toml:"thresholds"`      // umbrales de confianza para la curva de acierto
	ScoreTolerance float64   `toml:"score_tolerance"` // score: acierto si |valor - esperado| <= tolerancia
}

func LoadEvaluation(path string, d *Decisions) (*Evaluation, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	e := Evaluation{Run: Run{OutputDir: "results", Concurrency: 4, Timeout: "2m"}, Scoring: Scoring{ScoreTolerance: 0.5}}
	if err := toml.NewDecoder(bytesReader(b)).DisallowUnknownFields().Decode(&e); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var errs []error
	if e.Run.Name == "" || e.Run.Dataset == "" {
		errs = append(errs, errors.New("run.name y run.dataset son obligatorios"))
	}
	if e.Run.Concurrency < 1 {
		errs = append(errs, errors.New("run.concurrency debe ser >= 1"))
	}
	if _, err := time.ParseDuration(e.Run.Timeout); err != nil {
		errs = append(errs, fmt.Errorf("run.timeout: %w", err))
	}
	if len(e.Targets) == 0 {
		errs = append(errs, errors.New("targets vacío"))
	}
	for _, t := range e.Targets {
		if _, err := d.Resolve(t); err != nil {
			errs = append(errs, fmt.Errorf("targets: %w", err))
		}
	}
	for _, th := range e.Scoring.Thresholds {
		if th < 0 || th > 1 {
			errs = append(errs, fmt.Errorf("scoring.thresholds: %v fuera de 0..1", th))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &e, nil
}

func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }
