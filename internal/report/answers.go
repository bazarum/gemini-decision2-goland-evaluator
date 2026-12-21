package report

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/juantomas/decision-evaluator/internal/dataset"
	"github.com/juantomas/decision-evaluator/internal/decision"
	"github.com/juantomas/decision-evaluator/internal/runner"
)

type answerRow struct {
	ItemID             string             `json:"item_id"`
	Target             string             `json:"target"`
	QuestionID         string             `json:"question_id"`
	Kind               decision.Kind      `json:"kind"`
	Tags               []string           `json:"tags"`
	Expected           string             `json:"expected"`
	ExpectedScore      *int               `json:"expected_score_index"`
	Noul               *float64           `json:"noul"`
	Choice             *string            `json:"choice"`
	Score              *float64           `json:"score"`
	Probabilities      map[string]float64 `json:"probabilities"`
	Confidence         *float64           `json:"confidence"`
	ProviderConfidence *float64           `json:"provider_confidence"`
	Model              *string            `json:"model"`
	Correct            *bool              `json:"correct"`
	Fallback           *bool              `json:"fallback"`
	Latency            *int64             `json:"latency_ms"`
	TerminalError      *decision.Class    `json:"terminal_error_class"`
	Attempts           []attemptRow       `json:"attempts"`
}

type attemptRow struct {
	Model         string          `json:"model"`
	Provider      string          `json:"provider"`
	ProviderModel *string         `json:"provider_model"`
	Outcome       string          `json:"outcome"`
	Error         *decision.Class `json:"error_class"`
	Latency       *int64          `json:"latency_ms"`
	InputTokens   *int            `json:"input_tokens"`
	OutputTokens  *int            `json:"output_tokens"`
}

func answerRows(in Input, run runMetadata) ([]answerRow, error) {
	items := make(map[string]dataset.Item, len(in.Items))
	for _, item := range in.Items {
		items[item.ID] = item
	}
	var keys []string
	for _, provider := range in.Decisions.Providers {
		if key, _ := provider.APIKey(); key != "" {
			keys = append(keys, key)
		}
	}

	rows := make([]answerRow, 0, len(in.Outcomes))
	for _, outcome := range in.Outcomes {
		item, ok := items[outcome.ItemID]
		if !ok {
			return nil, fmt.Errorf("report: unknown item %q", outcome.ItemID)
		}
		chain := run.ModelChains[outcome.Target]
		if len(chain) == 0 {
			return nil, fmt.Errorf("report: unknown target %q", outcome.Target)
		}
		row, err := makeAnswerRow(item, outcome, chain[0], run.ScoreTolerance)
		if err != nil {
			return nil, err
		}
		for _, attempt := range outcome.Result.Attempts {
			trace := attemptRow{
				Model: attempt.Model, Provider: in.Decisions.Models[attempt.Model].Provider,
				Latency: new(attempt.Latency.Milliseconds()),
			}
			if attempt.Class != "" {
				trace.Outcome = "error"
				trace.Error = new(attempt.Class)
			} else {
				trace.Outcome = "answered"
				response := outcome.Result.Response
				if version := response.ProviderModel; version != "" && !containsKey(version, keys) {
					trace.ProviderModel = &version
				}
				if !response.Usage.InputUnknown {
					trace.InputTokens = new(response.Usage.InputTokens)
				}
				if !response.Usage.OutputUnknown {
					trace.OutputTokens = new(response.Usage.OutputTokens)
				}
			}
			row.Attempts = append(row.Attempts, trace)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func containsKey(value string, keys []string) bool {
	return slices.ContainsFunc(keys, func(key string) bool { return strings.Contains(value, key) })
}

func makeAnswerRow(item dataset.Item, outcome runner.Outcome, first string, tolerance float64) (answerRow, error) {
	row := answerRow{
		ItemID: item.ID, Target: outcome.Target, QuestionID: item.Question.ID, Kind: item.Question.Kind,
		Tags: append([]string{}, item.Tags...), Expected: item.Expected,
		Attempts: make([]attemptRow, 0, len(outcome.Result.Attempts)),
	}
	if row.Kind == decision.KindScore {
		row.ExpectedScore = new(dataset.LevelIndex(item.Question.Levels, item.Expected))
	}
	if outcome.Duration != nil {
		row.Latency = new(outcome.Duration.Milliseconds())
	}
	if outcome.Err != nil {
		class := decision.ClassOf(outcome.Err)
		attempts := outcome.Result.Attempts
		if errors.Is(outcome.Err, decision.ErrAllFailed) && len(attempts) > 0 {
			class = attempts[len(attempts)-1].Class
		}
		row.TerminalError = &class
		return row, nil
	}

	response := outcome.Result.Response
	answer, ok := response.Answers[row.QuestionID]
	if !ok {
		return row, fmt.Errorf("report: missing normalized answer for item %q and target %q", row.ItemID, row.Target)
	}
	row.Model = new(response.Model)
	row.Fallback = new(outcome.Result.FellBack(first))
	row.Probabilities = answer.Probabilities
	row.Confidence = new(answer.Confidence)
	row.ProviderConfidence = answer.ProviderConfidence
	switch row.Kind {
	case decision.KindNoul:
		row.Noul = new(answer.Noul)
		row.Correct = new(row.discreteAnswer() == row.Expected)
	case decision.KindChoice:
		row.Choice = new(answer.Choice)
		row.Correct = new(answer.Choice == row.Expected)
	case decision.KindScore:
		row.Score = new(answer.Score)
		row.Correct = new(row.scoreError() <= tolerance)
	}
	return row, nil
}

func (row answerRow) scoreError() float64 {
	return math.Abs(*row.Score - float64(*row.ExpectedScore))
}

func (row answerRow) discreteAnswer() string {
	switch row.Kind {
	case decision.KindNoul:
		if *row.Noul >= 0.5 {
			return "yes"
		}
		return "no"
	case decision.KindChoice:
		return *row.Choice
	default:
		return fmt.Sprint(math.Ceil(*row.Score - 0.5))
	}
}
