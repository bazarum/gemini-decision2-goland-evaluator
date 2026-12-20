// Command evaluator runs a JSONL dataset against one or more decision models
// (local or remote), with fallback lists, and measures whether they are right.
//
//	evaluator config   [-decisions F] [-eval F]   validate and show the configuration
//	evaluator dataset  [-eval F]                  validate the dataset
//	evaluator run      [-decisions F] [-eval F]   run the evaluation (pending: HTTP adapters)
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/juantomas/decision-evaluator/internal/config"
	"github.com/juantomas/decision-evaluator/internal/dataset"
	"github.com/juantomas/decision-evaluator/internal/exitcode"
)

func main() { os.Exit(int(run(os.Args[1:]))) }

func run(args []string) exitcode.Code {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: evaluator <config|dataset|run> [flags]")
		return exitcode.Usage
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	decPath := fs.String("decisions", "configs/decisions.toml", "catalog of providers, models and fallback lists")
	evalPath := fs.String("eval", "configs/evaluation.toml", "evaluation definition")
	if err := fs.Parse(args[1:]); err != nil {
		return exitcode.Usage
	}
	d, err := config.LoadDecisions(*decPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitcode.Config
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
	case "run":
		fmt.Fprintln(os.Stderr, "run: not implemented yet (HTTP adapters and runner)")
		return exitcode.Internal
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", args[0])
		return exitcode.Usage
	}
}
