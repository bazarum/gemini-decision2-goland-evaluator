package runner_test

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/juantomas/decision-evaluator/internal/dataset"
	"github.com/juantomas/decision-evaluator/internal/decision"
	"github.com/juantomas/decision-evaluator/internal/runner"
)

func TestExecuteFallbackAndTerminalError(t *testing.T) {
	question := decision.Question{ID: "q", Kind: decision.KindNoul, Instructions: "Does the statement hold?"}
	items := []dataset.Item{
		{ID: "z-item", Question: question, Expected: "yes"},
		{ID: "a-item", Question: question, Expected: "yes"},
	}

	response := func(p float64) decision.Response {
		return decision.Response{Answers: map[string]decision.Answer{
			"q": {Kind: decision.KindNoul, Noul: p, Confidence: p, Probabilities: map[string]float64{"yes": p, "no": 1 - p}},
		}}
	}
	safety := &decision.Error{Class: decision.ClassSafety, Code: "prohibited_content"}
	first := &decision.Fake{Errs: []error{&decision.Error{Class: decision.ClassModelMissing}}, Resp: response(0.51)}
	backup := &decision.Fake{Resp: response(0.9)}
	guarded := &decision.Fake{Errs: []error{safety}, Resp: response(0.9)}
	guardedBackup := &decision.Fake{Resp: response(0.9)}
	targets := []runner.Target{
		{Name: "z-chain", Chain: decision.Chain{Targets: []decision.Target{
			{Name: "primary", Provider: "fake", Model: "primary-v1", Impl: first},
			{Name: "backup", Provider: "fake", Model: "backup-v1", Impl: backup},
		}}},
		{Name: "a-chain", Chain: decision.Chain{Targets: []decision.Target{
			{Name: "guarded", Provider: "fake", Model: "guarded-v1", Impl: guarded},
			{Name: "guarded-backup", Provider: "fake", Model: "guarded-backup-v1", Impl: guardedBackup},
		}}},
	}

	outcomes, err := runner.Execute(context.Background(), items, targets, runner.Options{Concurrency: 1})
	if err != nil {
		t.Fatalf("Execute returned a run error: %v", err)
	}

	type attempt struct {
		model string
		try   int
		class decision.Class
	}
	want := []struct {
		target, item, model string
		err                 error
		attempts            []attempt
	}{
		{"z-chain", "z-item", "backup", nil, []attempt{{"primary", 0, decision.ClassModelMissing}, {"backup", 0, ""}}},
		{"z-chain", "a-item", "primary", nil, []attempt{{"primary", 0, ""}}},
		{"a-chain", "z-item", "", safety, []attempt{{"guarded", 0, decision.ClassSafety}}},
		{"a-chain", "a-item", "guarded", nil, []attempt{{"guarded", 0, ""}}},
	}
	if len(outcomes) != len(want) {
		t.Fatalf("Execute returned %d outcomes, want %d", len(outcomes), len(want))
	}
	for i, expected := range want {
		got := outcomes[i]
		if got.Target != expected.target || got.ItemID != expected.item {
			t.Errorf("outcome %d = (%q, %q), want (%q, %q)", i, got.Target, got.ItemID, expected.target, expected.item)
		}
		if !errors.Is(got.Err, expected.err) {
			t.Errorf("outcome %d error = %v, want %v", i, got.Err, expected.err)
		}
		if got.Result.Response.Model != expected.model {
			t.Errorf("outcome %d model = %q, want %q", i, got.Result.Response.Model, expected.model)
		}
		var trace []attempt
		for _, a := range got.Result.Attempts {
			trace = append(trace, attempt{a.Model, a.Try, a.Class})
		}
		if !slices.Equal(trace, expected.attempts) {
			t.Errorf("outcome %d attempts = %+v, want %+v", i, trace, expected.attempts)
		}
	}
	if answer, ok := outcomes[1].Result.Response.Answers["q"]; !ok || !(math.Abs(answer.Confidence-0.51) <= 1e-9) {
		t.Errorf("low-confidence answer = %+v, want the first model's answer with confidence 0.51", answer)
	}
	if backup.Calls != 1 || guardedBackup.Calls != 0 {
		t.Errorf("backup calls = %d and %d, want 1 fallback call and 0 after safety", backup.Calls, guardedBackup.Calls)
	}
}
