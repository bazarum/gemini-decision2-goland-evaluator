// Command evaluator runs a JSONL dataset against one or more decision models
// (local or remote), with fallback lists, and measures whether they are right.
//
//	evaluator config   [-decisions F] [-eval F]   validate and show the configuration
//	evaluator dataset  [-eval F]                  validate the dataset
//	evaluator check    [-decisions F] [-eval F] [target]   resolve model selection
//	evaluator run      [-decisions F] [-eval F]   prepare the evaluation
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/juantomas/decision-evaluator/internal/config"
	"github.com/juantomas/decision-evaluator/internal/dataset"
	"github.com/juantomas/decision-evaluator/internal/decision"
	"github.com/juantomas/decision-evaluator/internal/exitcode"
	"github.com/juantomas/decision-evaluator/internal/report"
	"github.com/juantomas/decision-evaluator/internal/runner"
)

func main() { os.Exit(int(run(os.Args[1:]))) }

func run(args []string) exitcode.Code {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: evaluator <config|dataset|check|run> [flags] [target]")
		return exitcode.Usage
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	decPath := fs.String("decisions", "configs/decisions.toml", "catalog of providers, models and fallback lists")
	evalPath := fs.String("eval", "configs/evaluation.toml", "evaluation definition")
	if err := fs.Parse(args[1:]); err != nil {
		return exitcode.Usage
	}
	if args[0] == "check" && fs.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "usage: evaluator check [-decisions F] [-eval F] [target]")
		return exitcode.Usage
	}
	d, err := config.LoadDecisions(*decPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitcode.Config
	}
	if args[0] == "check" && fs.NArg() == 1 {
		return checkTargets(d, fs.Args())
	}
	e, err := config.LoadEvaluation(*evalPath, d)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitcode.Config
	}
	switch args[0] {
	case "config":
		for _, t := range e.Targets {
			rs, _ := d.Resolve(t)
			fmt.Printf("%s:", t)
			for _, r := range rs {
				fmt.Printf(" %s(%s/%s, local=%v, timeout=%s, retries=%d)", r.Name, r.ProviderName, r.Model.Model, r.Provider.Local, r.Timeout, r.Retries)
			}
			fmt.Println()
		}
		return exitcode.Success
	case "dataset":
		items, err := dataset.Load(e.Run.Dataset)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitcode.Config
		}
		fmt.Printf("%s: %d valid items\n", e.Run.Dataset, len(items))
		return exitcode.Success
	case "check":
		return checkTargets(d, e.Targets)
	case "run":
		return runEvaluation(d, e)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", args[0])
		return exitcode.Usage
	}
}

func checkTargets(d *config.Decisions, names []string) exitcode.Code {
	for _, name := range names {
		if _, err := d.Resolve(name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitcode.Config
		}
	}
	return notImplemented()
}

func runEvaluation(d *config.Decisions, e *config.Evaluation) exitcode.Code {
	targets := make([]runner.Target, 0, len(e.Targets))
	for _, name := range e.Targets {
		models, err := d.Resolve(name)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitcode.Config
		}
		chain := decision.Chain{Targets: make([]decision.Target, 0, len(models))}
		for _, model := range models {
			target, err := decision.TargetFromResolved(model)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return exitcode.Config
			}
			chain.Targets = append(chain.Targets, target)
		}
		targets = append(targets, runner.Target{Name: name, Chain: chain})
	}
	items, err := dataset.Load(e.Run.Dataset)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitcode.Config
	}
	// Prepare the runner targets and report input for the CLI stub.
	_ = targets
	_ = report.Input{Evaluation: *e, Decisions: d, Items: items}
	return notImplemented()
}

func notImplemented() exitcode.Code {
	fmt.Fprintln(os.Stderr, "not implemented")
	return exitcode.Internal
}
