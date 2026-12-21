package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/juantomas/decision-evaluator/internal/config"
	"github.com/juantomas/decision-evaluator/internal/dataset"
	"github.com/juantomas/decision-evaluator/internal/decision"
	"github.com/juantomas/decision-evaluator/internal/exitcode"
	"github.com/juantomas/decision-evaluator/internal/report"
	"github.com/juantomas/decision-evaluator/internal/runner"
)

func runEvaluation(d *config.Decisions, e *config.Evaluation) exitcode.Code {
	items, err := dataset.Load(e.Run.Dataset)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitcode.Config
	}

	targets := make([]runner.Target, 0, len(e.Targets))
	var providers []config.Provider
	for _, name := range e.Targets {
		models, err := d.Resolve(name)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitcode.Config
		}
		chain := decision.Chain{Targets: make([]decision.Target, 0, len(models))}
		for _, model := range models {
			if model.Provider.RequiresAPIKey() && model.Provider.APIKeyEnv == "" {
				fmt.Fprintf(os.Stderr, "provider %s requires api_key_env\n", model.ProviderName)
				return exitcode.Config
			}
			target, err := decision.TargetFromResolved(model)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return exitcode.Config
			}
			providers = append(providers, model.Provider)
			chain.Targets = append(chain.Targets, target)
		}
		targets = append(targets, runner.Target{Name: name, Chain: chain})
	}

	for _, provider := range providers {
		if _, err := provider.APIKey(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitcode.Environment
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	timeout, _ := time.ParseDuration(e.Run.Timeout) // validated by LoadEvaluation
	dir := filepath.Join(e.Run.OutputDir, e.Run.Name, time.Now().Format("20060102-150405"))
	outcomes, err := runner.Execute(ctx, items, targets, runner.Options{Concurrency: e.Run.Concurrency, Timeout: timeout})
	if err != nil {
		fmt.Fprintf(os.Stderr, "evaluation interrupted: %v\n", err)
		return exitcode.Environment
	}
	if err := report.Write(dir, report.Input{Evaluation: *e, Decisions: d, Items: items, Outcomes: outcomes}); err != nil {
		fmt.Fprintf(os.Stderr, "cannot write evaluation results: %v\n", err)
		return exitcode.Environment
	}
	fmt.Printf("Results written to %s\n", dir)
	for _, outcome := range outcomes {
		if outcome.Err != nil {
			return exitcode.Controlled
		}
	}
	return exitcode.Success
}
