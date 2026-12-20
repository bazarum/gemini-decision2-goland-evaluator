// Command evaluator ejecuta un dataset JSONL contra uno o varios modelos de
// decisión (locales o remotos), con listas de fallback, y mide si aciertan.
//
//	evaluator config   [-decisions F] [-eval F]   valida y muestra la configuración
//	evaluator dataset  [-eval F]                  valida el dataset
//	evaluator run      [-decisions F] [-eval F]   ejecuta (pendiente: adaptadores HTTP)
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
		fmt.Fprintln(os.Stderr, "uso: evaluator <config|dataset|run> [flags]")
		return exitcode.Usage
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	decPath := fs.String("decisions", "configs/decisions.toml", "catálogo de proveedores, modelos y fallback")
	evalPath := fs.String("eval", "configs/evaluation.toml", "definición de la evaluación")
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
		fmt.Printf("%s: %d casos válidos\n", e.Run.Dataset, len(items))
		return exitcode.Success
	case "run":
		fmt.Fprintln(os.Stderr, "run: pendiente de implementar (adaptadores HTTP y runner)")
		return exitcode.Internal
	default:
		fmt.Fprintf(os.Stderr, "orden desconocida %q\n", args[0])
		return exitcode.Usage
	}
}
