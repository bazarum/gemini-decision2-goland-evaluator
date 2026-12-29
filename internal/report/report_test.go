package report_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/juantomas/decision-evaluator/internal/config"
	"github.com/juantomas/decision-evaluator/internal/dataset"
	"github.com/juantomas/decision-evaluator/internal/decision"
	"github.com/juantomas/decision-evaluator/internal/report"
	"github.com/juantomas/decision-evaluator/internal/runner"
)

type object = map[string]any

func TestWriteRunMetrics(t *testing.T) {
	in := metricsInput()
	dir := t.TempDir()
	if err := report.Write(dir, in); err != nil {
		t.Fatal(err)
	}

	t.Run("answers", func(t *testing.T) {
		type pair struct{ target, item string }
		want := map[pair]any{
			{"a", "binary"}: true, {"b", "binary"}: true,
			{"a", "score-edge"}: true, {"b", "score-edge"}: true,
			{"a", "score-over"}: false, {"b", "score-over"}: false,
			{"a", "agree"}: false, {"b", "agree"}: false,
			{"a", "disagree"}: false, {"b", "disagree"}: false,
			{"a", "low"}: false, {"b", "low"}: false,
			{"a", "missing"}: false, {"b", "missing"}: nil,
		}
		lines := strings.Split(strings.TrimSuffix(readOutput(t, dir, "answers.jsonl"), "\n"), "\n")
		for i, line := range lines {
			row := decodeObject(t, line)
			target, _ := row["target"].(string)
			item, _ := row["item_id"].(string)
			key := pair{target, item}
			correct, ok := want[key]
			if !ok {
				t.Errorf("line %d has an unexpected or duplicate pair %v", i+1, key)
				continue
			}
			delete(want, key)
			path := target + "/" + item
			checkJSONField(t, path, row, "correct", correct)
			switch key {
			case pair{"a", "agree"}:
				checkJSONField(t, path, row, "fallback", true)
				checkJSONField(t, path, row, "model", "m2")
				checkJSONField(t, path, row, "terminal_error_class", nil)
				checkJSONField(t, path, row, "latency_ms", 55)
			case pair{"b", "missing"}:
				checkJSONField(t, path, row, "fallback", nil)
				checkJSONField(t, path, row, "terminal_error_class", "network")
				checkJSONField(t, path, row, "latency_ms", 90)
			default:
				checkJSONField(t, path, row, "fallback", false)
			}
		}
		if len(want) != 0 {
			t.Errorf("missing answer rows: %v", want)
		}
	})

	// Compute the expected values from the fixture, without using the report's
	// normalization or aggregation. B's 90 ms failure contributes to both ranks.
	noulA, noulB := 0.1*0.1, 0.2*0.2
	choiceA := 0.9*0.9 + 0.9*0.9
	choiceB := (0.8*0.8 + 0.8*0.8 + choiceA + 0.75*0.75 + 0.75*0.75) / 3
	scoreError := (0.25 + 0.375) / 2
	costA := (40*1.0 + 8*2.0 + 20*3.0 + 4*4.0) / 1_000_000
	costB := (40*2.0 + 0*0.0) / 1_000_000
	curve := func(coverage, accuracy float64) []any {
		return []any{
			object{"threshold": 0.8, "coverage": coverage, "accuracy": accuracy},
			object{"threshold": 1.0, "coverage": 0.0, "accuracy": nil},
		}
	}

	t.Run("summary", func(t *testing.T) {
		summary := decodeObject(t, readOutput(t, dir, "summary.json"))
		targets := jsonObject(t, summary, "targets")
		a := jsonObject(t, targets, "a")
		b := jsonObject(t, targets, "b")
		for _, check := range []struct {
			name string
			got  object
			want object
		}{
			{"a", a, object{
				"total_items": 7, "answered": 7, "accuracy": 2.0 / 7, "thresholds": curve(5.0/7, 1.0/5),
				"brier": object{"noul": noulA, "choice": choiceA}, "score_error": scoreError,
				"latency_ms": object{"p50": 45, "p95": 75}, "tokens": object{"input": 60, "output": 12}, "cost_eur": costA,
				"fallback": object{"count": 1, "rate": 1.0 / 7, "by_model": object{"m2": 1}},
				"errors":   object{},
			}},
			{"b", b, object{
				"total_items": 7, "answered": 6, "accuracy": 2.0 / 6, "thresholds": curve(3.0/6, 1.0/3),
				"brier": object{"noul": noulB, "choice": choiceB}, "score_error": scoreError,
				"latency_ms": object{"p50": 40, "p95": 90}, "tokens": object{"input": 40, "output": 0}, "cost_eur": costB,
				"fallback": object{"count": 0, "rate": 0.0, "by_model": object{}},
				"errors":   object{"network": 1},
			}},
		} {
			checkJSONFields(t, check.name, check.got, check.want)
		}

		tagsA := jsonObject(t, a, "by_tag")
		tagsB := jsonObject(t, b, "by_tag")
		checkJSONFields(t, "a.by_tag.hard", jsonObject(t, tagsA, "hard"), object{
			"total_items": 3, "answered": 3, "accuracy": 1.0 / 3, "thresholds": curve(1.0/3, 0),
			"brier": object{"noul": nil, "choice": choiceA}, "score_error": scoreError,
			"latency_ms": object{"p50": 30, "p95": 55}, "tokens": object{"input": 20, "output": 4}, "cost_eur": costA - 56.0/1_000_000,
			"fallback": object{"count": 1, "rate": 1.0 / 3, "by_model": object{"m2": 1}},
			"errors":   object{},
		})
		checkJSONFields(t, "a.by_tag.false_premise", jsonObject(t, tagsA, "false_premise"), object{
			"total_items": 1, "answered": 1, "accuracy": 1.0,
		})
		checkJSONFields(t, "b.by_tag.false_premise", jsonObject(t, tagsB, "false_premise"), object{
			"total_items": 1, "answered": 1, "accuracy": 1.0, "latency_ms": object{"p50": 0, "p95": 0},
		})
		checkJSONFields(t, "b.by_tag.wrong_expected", jsonObject(t, tagsB, "wrong_expected"), object{
			"total_items": 4, "answered": 3, "accuracy": 0.0, "errors": object{"network": 1},
		})
		checkJSONFields(t, "b.by_tag.unanswered", jsonObject(t, tagsB, "unanswered"), object{
			"total_items": 1, "answered": 0, "accuracy": nil,
			"thresholds": []any{
				object{"threshold": 0.8, "coverage": nil, "accuracy": nil},
				object{"threshold": 1.0, "coverage": nil, "accuracy": nil},
			},
			"brier": object{"noul": nil, "choice": nil}, "score_error": nil,
			"latency_ms": object{"p50": 90, "p95": 90}, "tokens": object{"input": 0, "output": 0}, "cost_eur": 0.0,
			"fallback": object{"count": 0, "rate": nil, "by_model": object{}},
			"errors":   object{"network": 1},
		})

		trap := func(flagged, total int) object {
			return object{"flagged": flagged, "total": total, "detection_rate": float64(flagged) / float64(total)}
		}
		suspicious := trap(1, 4)
		suspicious["by_tag"] = object{
			"wrong_expected": trap(1, 4), "hard": trap(1, 1),
			"disagreement": trap(0, 1), "low_confidence": trap(0, 1), "unanswered": trap(0, 1),
		}
		checkJSONField(t, "summary", summary, "suspicious", suspicious)
	})

	t.Run("markdown", func(t *testing.T) {
		md := readOutput(t, dir, "report.md")
		percent := func(rate float64) string { return fmt.Sprintf("%.2f%%", 100*rate) }
		for _, row := range [][]any{
			{"a", "7", "7", percent(2.0 / 7)},
			{"b", "7", "6", percent(2.0 / 6)},
			{"a", 0.8, percent(5.0 / 7), percent(1.0 / 5)},
			{"b", 0.8, percent(3.0 / 6), percent(1.0 / 3)},
			{"b", 1.0, "0.00%", "—"},
			{"a", noulA, choiceA, scoreError},
			{"a", "45", "75", "60", "12", fmt.Sprintf("%.6f", costA)},
			{"b", "40", "90", "40", "0", fmt.Sprintf("%.6f", costB)},
			{"a", "1", percent(1.0 / 7), regexp.MustCompile(`\bm2\b[^[:alnum:]]+1\b`)},
			{"b", regexp.MustCompile(`\bnetwork\b[^[:alnum:]]+1\b`)},
			{regexp.MustCompile(`(?i)^overall$`), "1", "4", "25.00%"},
			{"wrong_expected", "1", "4", "25.00%"},
			{"hard", "1", "1", "100.00%"},
			{"disagreement", "0", "1", "0.00%"},
			{"low_confidence", "0", "1", "0.00%"},
			{"unanswered", "0", "1", "0.00%"},
			{"a", "hard", "3", "3", percent(1.0 / 3)},
			{"b", "false_premise", "1", "1", "100.00%"},
			{"b", "unanswered", "1", "0", "—"},
		} {
			checkMarkdownRow(t, md, row)
		}
	})
}

func metricsInput() report.Input {
	binary := decision.Question{ID: "q", Kind: decision.KindNoul, Instructions: "Does the statement hold?"}
	score := decision.Question{ID: "q", Kind: decision.KindScore, Instructions: "Choose the level.", Levels: []string{"low", "high"}}
	choice := decision.Question{
		ID: "q", Kind: decision.KindChoice, Instructions: "Choose an option.",
		Options: []decision.Option{{ID: "x"}, {ID: "y"}, {ID: "z"}},
	}
	items := []dataset.Item{
		{ID: "binary", Question: binary, Expected: "no", Tags: []string{"false_premise"}},
		{ID: "score-edge", Question: score, Expected: "low", Tags: []string{"hard"}},
		{ID: "score-over", Question: score, Expected: "low", Tags: []string{"hard"}},
		{ID: "agree", Question: choice, Expected: "x", Tags: []string{"hard", "wrong_expected"}},
		{ID: "disagree", Question: choice, Expected: "x", Tags: []string{"disagreement", "wrong_expected"}},
		{ID: "low", Question: choice, Expected: "x", Tags: []string{"low_confidence", "wrong_expected"}},
		{ID: "missing", Question: choice, Expected: "x", Tags: []string{"unanswered", "wrong_expected"}},
	}
	binaryAnswer := func(pYes, pNo float64) decision.Answer {
		return decision.Answer{Kind: binary.Kind, Noul: pYes, Confidence: pNo, Probabilities: map[string]float64{"yes": pYes, "no": pNo}}
	}
	choiceAnswer := func(id string, p float64) decision.Answer {
		distribution := map[string]float64{"x": 1 - p, "y": 0, "z": 0}
		distribution[id] = p
		return decision.Answer{Kind: choice.Kind, Choice: id, Confidence: p, Probabilities: distribution}
	}
	atEdge := decision.Answer{Kind: score.Kind, Score: 0.25, Confidence: 0.25, Probabilities: map[string]float64{"0": 0.75, "1": 0.25}}
	overEdge := decision.Answer{Kind: score.Kind, Score: 0.375, Confidence: 0.0625, Probabilities: map[string]float64{"0": 0.625, "1": 0.375}}
	answered := func(target, item, model string, ms time.Duration, input, output int, answer decision.Answer) runner.Outcome {
		duration := ms * time.Millisecond
		// Attempt latency is distinct from the measured duration of the pair.
		return runner.Outcome{
			Target: target, ItemID: item, Duration: &duration,
			Result: decision.Result{
				Response: decision.Response{
					Model: model, Provider: "p", Answers: map[string]decision.Answer{"q": answer},
					Usage: decision.Usage{InputTokens: input, OutputTokens: output}, Latency: duration / 2,
				},
				Attempts: []decision.Attempt{{Model: model, Latency: duration / 2}},
			},
		}
	}

	fallback := answered("a", "agree", "m2", 55, 20, 4, choiceAnswer("y", 0.9))
	fallback.Result.Attempts = append([]decision.Attempt{{Model: "m1", Class: decision.ClassModelMissing, Latency: 5 * time.Millisecond}}, fallback.Result.Attempts...)
	failureDuration := 90 * time.Millisecond
	failure := runner.Outcome{
		Target: "b", ItemID: "missing", Duration: &failureDuration,
		Err: fmt.Errorf("%w: %w", decision.ErrAllFailed, &decision.Error{Class: decision.ClassNetwork}),
		Result: decision.Result{Attempts: []decision.Attempt{
			{Model: "m3", Try: 0, Class: decision.ClassOverloaded, Latency: 5 * time.Millisecond},
			{Model: "m3", Try: 1, Class: decision.ClassNetwork, Latency: 5 * time.Millisecond},
			{Model: "m3", Try: 2, Class: decision.ClassNetwork, Latency: 5 * time.Millisecond},
		}},
	}
	return report.Input{
		Evaluation: config.Evaluation{
			Run:     config.Run{Name: "test-metrics"},
			Targets: []string{"a", "b"},
			Scoring: config.Scoring{Thresholds: []float64{0.8, 1}, ScoreTolerance: 0.25},
		},
		Decisions: &config.Decisions{
			Providers: map[string]config.Provider{"p": {API: config.APITypeSafe, BaseURL: "http://unused.invalid"}},
			Models: map[string]config.Model{
				"m1": {Provider: "p", Model: "m1-v1", PriceInputEUR: 1, PriceOutputEUR: 2},
				"m2": {Provider: "p", Model: "m2-v1", PriceInputEUR: 3, PriceOutputEUR: 4},
				"m3": {Provider: "p", Model: "m3-v1", PriceInputEUR: 2},
			},
			Fallback: map[string]config.List{
				"a": {Models: []string{"m1", "m2"}},
				"b": {Models: []string{"m3"}},
			},
		},
		Items: items,
		Outcomes: []runner.Outcome{
			answered("a", "binary", "m1", 10, 10, 2, binaryAnswer(0.1, 0.9)),
			answered("a", "score-edge", "m1", 25, 0, 0, atEdge),
			answered("a", "score-over", "m1", 30, 0, 0, overEdge),
			fallback,
			answered("a", "disagree", "m1", 45, 10, 2, choiceAnswer("y", 0.9)),
			answered("a", "low", "m1", 65, 10, 2, choiceAnswer("y", 0.9)),
			answered("a", "missing", "m1", 75, 10, 2, choiceAnswer("y", 0.9)),
			answered("b", "binary", "m3", 0, 10, 0, binaryAnswer(0.2, 0.8)),
			answered("b", "score-edge", "m3", 20, 0, 0, atEdge),
			answered("b", "score-over", "m3", 30, 0, 0, overEdge),
			answered("b", "agree", "m3", 40, 10, 0, choiceAnswer("y", 0.8)),
			answered("b", "disagree", "m3", 50, 10, 0, choiceAnswer("z", 0.9)),
			answered("b", "low", "m3", 60, 10, 0, choiceAnswer("y", 0.75)),
			failure,
		},
	}
}

func readOutput(t *testing.T, dir, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func decodeObject(t *testing.T, data string) object {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.UseNumber()
	var value object
	if !json.Valid([]byte(data)) {
		t.Fatalf("invalid JSON: %s", data)
	}
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func jsonObject(t *testing.T, parent object, key string) object {
	t.Helper()
	value, ok := parent[key].(object)
	if !ok {
		t.Fatalf("%s = %v, want JSON object", key, parent[key])
	}
	return value
}

func checkJSONFields(t *testing.T, path string, got, want object) {
	t.Helper()
	for key, value := range want {
		checkJSONField(t, path, got, key, value)
	}
}

func checkJSONField(t *testing.T, path string, got object, key string, want any) {
	t.Helper()
	value, ok := got[key]
	if !ok {
		t.Errorf("%s.%s is missing, want %v", path, key, want)
		return
	}
	checkJSONValue(t, path+"."+key, value, want)
}

func checkJSONValue(t *testing.T, path string, got, want any) {
	t.Helper()
	switch expected := want.(type) {
	case object:
		if value, ok := got.(object); ok {
			if len(value) != len(expected) {
				t.Errorf("%s = %v, want keys of %v", path, value, expected)
			}
			checkJSONFields(t, path, value, expected)
			return
		}
	case []any:
		if value, ok := got.([]any); ok && len(value) == len(expected) {
			for i, entry := range expected {
				checkJSONValue(t, fmt.Sprintf("%s[%d]", path, i), value[i], entry)
			}
			return
		}
	case int:
		if value, ok := got.(json.Number); ok {
			if n, err := value.Int64(); err == nil && n == int64(expected) {
				return
			}
		}
	case float64:
		if value, ok := got.(json.Number); ok {
			if n, err := value.Float64(); err == nil && math.Abs(n-expected) <= 1e-9 {
				return
			}
		}
	default:
		if got == want {
			return
		}
	}
	t.Errorf("%s = %v (%T), want %v (%T)", path, got, got, want, want)
}

func checkMarkdownRow(t *testing.T, markdown string, want []any) {
	t.Helper()
	for line := range strings.Lines(markdown) {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(cells) < len(want) {
			continue
		}
		match := true
		for i, expected := range want {
			cell := strings.Trim(strings.TrimSpace(cells[i]), "`")
			switch expected := expected.(type) {
			case string:
				match = cell == expected
			case float64:
				value, err := strconv.ParseFloat(cell, 64)
				match = err == nil && math.Abs(value-expected) <= 1e-9
			case *regexp.Regexp:
				match = expected.MatchString(cell)
			}
			if !match {
				break
			}
		}
		if match {
			return
		}
	}
	t.Errorf("report.md has no table row starting with %v", want)
}
