// Command evaluator runs a JSONL dataset against one or more decision models
// (local or remote), with fallback lists, and measures whether they are right.
//
//	evaluator config   [-decisions F] [-eval F]   validate and show the configuration
//	evaluator dataset  [-decisions F] [-eval F]   validate the dataset
//	evaluator check    [-decisions F] [-eval F] [target]   probe each selected model
//	evaluator run      [-decisions F] [-eval F]   run the evaluation
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/juantomas/decision-evaluator/internal/config"
	"github.com/juantomas/decision-evaluator/internal/dataset"
	"github.com/juantomas/decision-evaluator/internal/exitcode"
)

const usage = `Usage:
  evaluator config  [-decisions F] [-eval F]           Validate both TOML files
  evaluator dataset [-decisions F] [-eval F]           Validate the JSONL dataset
  evaluator check   [-decisions F] [-eval F] [target]  Probe each selected model
  evaluator run     [-decisions F] [-eval F]           Run the evaluation and write reports

With a target, check selects a model or list from the catalog.
Without a target, check probes the models selected by the evaluation.
Defaults are configs/decisions.toml and configs/evaluation.toml.`

func main() { os.Exit(int(run(os.Args[1:]))) }

func run(args []string) exitcode.Code {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return exitcode.Usage
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Println(usage)
		return exitcode.Success
	case "config", "dataset", "check", "run":
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", args[0])
		return exitcode.Usage
	}

	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), usage)
		fs.PrintDefaults()
	}
	decPath := fs.String("decisions", "configs/decisions.toml", "catalog of providers, models and fallback lists")
	evalPath := fs.String("eval", "configs/evaluation.toml", "evaluation definition")
	if err := fs.Parse(args[1:]); err != nil {
		return exitcode.Usage
	}
	if fs.NArg() > 1 || (args[0] != "check" && fs.NArg() != 0) {
		fs.Usage()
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
	}
	return exitcode.Usage
}
