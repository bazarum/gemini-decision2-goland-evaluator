package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/juantomas/decision-evaluator/internal/config"
	"github.com/juantomas/decision-evaluator/internal/decision"
	"github.com/juantomas/decision-evaluator/internal/exitcode"
)

func checkTargets(d *config.Decisions, names []string) exitcode.Code {
	probe := decision.Request{
		State: "2 + 2 = 4.",
		Questions: []decision.Question{
			{ID: "check", Kind: decision.KindNoul, Instructions: "Does 2 + 2 equal 4?"},
		},
	}
	code := exitcode.Success
	for _, name := range names {
		models, err := d.Resolve(name)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitcode.Config
		}
		for _, model := range models {
			target, err := decision.TargetFromResolved(model)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return exitcode.Config
			}
			outcome := probeModel(target, model.Provider, probe)
			if code == exitcode.Success || outcome == exitcode.Environment {
				code = outcome
			}
		}
	}
	return code
}

func probeModel(target decision.Target, provider config.Provider, probe decision.Request) exitcode.Code {
	chain := decision.Chain{Targets: []decision.Target{target}}
	result, err := chain.Decide(context.Background(), probe)
	fmt.Printf("%s %s", probeField(target.Name), probeField(target.Provider+"/"+target.Model))
	if err != nil {
		class := decision.ClassOf(err)
		fmt.Printf(" %s", class)
		if len(result.Attempts) > 0 {
			fmt.Printf(" latency=%s", result.Attempts[len(result.Attempts)-1].Latency)
		}
		fmt.Println()

		var adapterErr *decision.Error
		// Both adapters report missing credentials as auth without an HTTP status.
		if class == decision.ClassAuth && errors.As(err, &adapterErr) && adapterErr.Status == 0 {
			fmt.Fprintln(os.Stderr, err)
			return exitcode.Environment
		}
		return exitcode.Controlled
	}

	response := result.Response
	fmt.Print(" ok")
	if version := response.ProviderModel; version != "" {
		// A provider could echo the credential in its version field.
		if key, _ := provider.APIKey(); key != "" {
			version = strings.ReplaceAll(version, key, "[redacted]")
		}
		fmt.Printf(" version=%s", probeField(version))
	}
	fmt.Printf(" latency=%s input_tokens=%d output_tokens=%d\n",
		response.Latency, response.Usage.InputTokens, response.Usage.OutputTokens)
	return exitcode.Success
}

func probeField(value string) string {
	if strings.ContainsFunc(value, unicode.IsSpace) || strings.ContainsFunc(value, unicode.IsControl) {
		return strconv.Quote(value)
	}
	return value
}
