package config

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// Evaluation describes a run: which dataset, against which models or lists, and how to score.
type Evaluation struct {
	Run     Run      `toml:"run"`
	Targets []string `toml:"targets"` // models or lists from decisions.toml
	Scoring Scoring  `toml:"scoring"`
}

type Run struct {
	Name        string `toml:"name"`
	Dataset     string `toml:"dataset"`
	OutputDir   string `toml:"output_dir"`
	Concurrency int    `toml:"concurrency"`
	Timeout     string `toml:"timeout"` // cap per item, fallback included
}

type Scoring struct {
	Thresholds     []float64 `toml:"thresholds"`      // confidence thresholds for the accuracy curve
	ScoreTolerance float64   `toml:"score_tolerance"` // score: correct if |value - expected| <= tolerance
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
		errs = append(errs, errors.New("run.name and run.dataset are required"))
	} else if e.Run.Name == "." || e.Run.Name == ".." || !filepath.IsLocal(e.Run.Name) || filepath.Base(e.Run.Name) != e.Run.Name {
		errs = append(errs, errors.New("run.name must be a single directory name"))
	}
	if e.Run.OutputDir == "" {
		e.Run.OutputDir = "results"
	}
	if e.Run.Concurrency < 1 {
		errs = append(errs, errors.New("run.concurrency must be >= 1"))
	}
	if timeout, err := time.ParseDuration(e.Run.Timeout); err != nil {
		errs = append(errs, fmt.Errorf("run.timeout: %w", err))
	} else if timeout <= 0 {
		errs = append(errs, errors.New("run.timeout must be positive"))
	}
	if len(e.Targets) == 0 {
		errs = append(errs, errors.New("targets is empty"))
	}
	seen := make(map[string]bool, len(e.Targets))
	for _, t := range e.Targets {
		if seen[t] {
			errs = append(errs, fmt.Errorf("targets: duplicate target %q", t))
		}
		seen[t] = true
		if _, err := d.Resolve(t); err != nil {
			errs = append(errs, fmt.Errorf("targets: %w", err))
		}
	}
	for _, th := range e.Scoring.Thresholds {
		if math.IsNaN(th) || th < 0 || th > 1 {
			errs = append(errs, fmt.Errorf("scoring.thresholds: %v outside 0..1", th))
		}
	}
	if v := e.Scoring.ScoreTolerance; math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		errs = append(errs, errors.New("scoring.score_tolerance must be finite and nonnegative"))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &e, nil
}

func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }
