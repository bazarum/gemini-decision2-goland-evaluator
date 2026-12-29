package report

import (
	"errors"
	"maps"
	"slices"

	"github.com/juantomas/decision-evaluator/internal/decision"
)

type runMetadata struct {
	Name           string              `json:"name"`
	ID             string              `json:"id"`
	Thresholds     []float64           `json:"thresholds"`
	ScoreTolerance float64             `json:"score_tolerance"`
	ModelChains    map[string][]string `json:"model_chains"`
	Prices         map[string]price    `json:"prices"`
}

type price struct {
	Input  float64 `json:"input_eur_per_million"`
	Output float64 `json:"output_eur_per_million"`
}

type runSummary struct {
	SchemaVersion int                      `json:"schema_version"`
	Run           runMetadata              `json:"run"`
	Targets       map[string]targetMetrics `json:"targets"`
	Suspicious    suspiciousMetrics        `json:"suspicious"`
}

type targetMetrics struct {
	metrics
	ByTag map[string]metrics `json:"by_tag"`
}

type metrics struct {
	TotalItems int                    `json:"total_items"`
	Answered   int                    `json:"answered"`
	Accuracy   *float64               `json:"accuracy"`
	Thresholds []thresholdMetrics     `json:"thresholds"`
	Brier      brierMetrics           `json:"brier"`
	ScoreError *float64               `json:"score_error"`
	Latency    latencyMetrics         `json:"latency_ms"`
	Tokens     tokenMetrics           `json:"tokens"`
	Cost       *float64               `json:"cost_eur"`
	Fallback   fallbackMetrics        `json:"fallback"`
	Errors     map[decision.Class]int `json:"errors"`
}

type thresholdMetrics struct {
	Threshold float64  `json:"threshold"`
	Coverage  *float64 `json:"coverage"`
	Accuracy  *float64 `json:"accuracy"`
}

type brierMetrics struct {
	Noul   *float64 `json:"noul"`
	Choice *float64 `json:"choice"`
}

type latencyMetrics struct {
	P50 *int64 `json:"p50"`
	P95 *int64 `json:"p95"`
}

type tokenMetrics struct {
	Input  *int `json:"input"`
	Output *int `json:"output"`
}

type fallbackMetrics struct {
	Count   int            `json:"count"`
	Rate    *float64       `json:"rate"`
	ByModel map[string]int `json:"by_model"`
}

type trapMetrics struct {
	Flagged int      `json:"flagged"`
	Total   int      `json:"total"`
	Rate    *float64 `json:"detection_rate"`
}

type suspiciousMetrics struct {
	trapMetrics
	ByTag map[string]trapMetrics `json:"by_tag"`
}

func resolveRun(id string, in Input) (runMetadata, error) {
	run := runMetadata{
		Name: in.Evaluation.Run.Name, ID: id,
		Thresholds:     append([]float64{}, in.Evaluation.Scoring.Thresholds...),
		ScoreTolerance: in.Evaluation.Scoring.ScoreTolerance,
		ModelChains:    make(map[string][]string),
		Prices:         make(map[string]price),
	}
	if in.Decisions == nil {
		return run, errors.New("report: missing decisions catalog")
	}
	for _, target := range in.Evaluation.Targets {
		resolved, err := in.Decisions.Resolve(target)
		if err != nil {
			return run, err
		}
		for _, model := range resolved {
			run.ModelChains[target] = append(run.ModelChains[target], model.Name)
			run.Prices[model.Name] = price{Input: model.Model.PriceInputEUR, Output: model.Model.PriceOutputEUR}
		}
	}
	return run, nil
}

func summarize(run runMetadata, rows []answerRow) runSummary {
	byTarget := make(map[string][]answerRow)
	traps := make(map[string][]answerRow)
	for _, row := range rows {
		byTarget[row.Target] = append(byTarget[row.Target], row)
		if slices.Contains(row.Tags, "wrong_expected") {
			traps[row.ItemID] = append(traps[row.ItemID], row)
		}
	}
	summary := runSummary{
		SchemaVersion: 1, Run: run, Targets: make(map[string]targetMetrics),
		Suspicious: summarizeTraps(traps, len(run.ModelChains)),
	}
	for target := range run.ModelChains {
		rows := byTarget[target]
		byTag := make(map[string][]answerRow)
		for _, row := range rows {
			for tag := range uniqueTags(row.Tags) {
				byTag[tag] = append(byTag[tag], row)
			}
		}
		entry := targetMetrics{metrics: summarizeRows(run, rows), ByTag: make(map[string]metrics)}
		for tag, tagged := range byTag {
			entry.ByTag[tag] = summarizeRows(run, tagged)
		}
		summary.Targets[target] = entry
	}
	return summary
}

func uniqueTags(tags []string) map[string]bool {
	unique := make(map[string]bool, len(tags))
	for _, tag := range tags {
		unique[tag] = true
	}
	return unique
}

func summarizeRows(run runMetadata, rows []answerRow) metrics {
	m := metrics{
		TotalItems: len(rows), Thresholds: make([]thresholdMetrics, 0, len(run.Thresholds)),
		Tokens: tokenMetrics{Input: new(0), Output: new(0)}, Cost: new(0.0),
		Fallback: fallbackMetrics{ByModel: make(map[string]int)}, Errors: make(map[decision.Class]int),
	}
	var correct int
	var noul, choice, score mean
	var latencies []int64
	for _, row := range rows {
		if row.Latency != nil {
			latencies = append(latencies, *row.Latency)
		}
		if row.TerminalError != nil {
			m.Errors[*row.TerminalError]++
			continue
		}
		m.Answered++
		if *row.Correct {
			correct++
		}
		if *row.Fallback {
			m.Fallback.Count++
			m.Fallback.ByModel[*row.Model]++
		}
		switch row.Kind {
		case decision.KindNoul:
			noul.add(squaredError(*row.Noul, row.Expected == "yes"))
		case decision.KindChoice:
			var sum float64
			for _, option := range slices.Sorted(maps.Keys(row.Probabilities)) {
				sum += squaredError(row.Probabilities[option], option == row.Expected)
			}
			choice.add(sum)
		case decision.KindScore:
			score.add(row.scoreError())
		}
		for _, attempt := range row.Attempts {
			if attempt.Outcome != "answered" {
				continue
			}
			price := run.Prices[attempt.Model]
			m.Tokens.Input = addTokens(m.Tokens.Input, attempt.InputTokens)
			m.Tokens.Output = addTokens(m.Tokens.Output, attempt.OutputTokens)
			m.Cost = addCost(m.Cost, attempt.InputTokens, price.Input)
			m.Cost = addCost(m.Cost, attempt.OutputTokens, price.Output)
		}
	}
	m.Accuracy = rate(correct, m.Answered)
	m.Fallback.Rate = rate(m.Fallback.Count, m.Answered)
	for _, threshold := range run.Thresholds {
		var covered, correct int
		for _, row := range rows {
			if row.Confidence == nil || *row.Confidence < threshold {
				continue
			}
			covered++
			if *row.Correct {
				correct++
			}
		}
		m.Thresholds = append(m.Thresholds, thresholdMetrics{
			Threshold: threshold, Coverage: rate(covered, m.Answered), Accuracy: rate(correct, covered),
		})
	}
	m.Brier = brierMetrics{Noul: noul.value(), Choice: choice.value()}
	m.ScoreError = score.value()
	if n := len(latencies); n > 0 {
		slices.Sort(latencies)
		m.Latency = latencyMetrics{P50: &latencies[(50*n-1)/100], P95: &latencies[(95*n-1)/100]}
	}
	return m
}

func rate(count, total int) *float64 {
	if total == 0 {
		return nil
	}
	return new(float64(count) / float64(total))
}

type mean struct {
	sum   float64
	count int
}

func (m *mean) add(value float64) {
	m.sum += value
	m.count++
}

func (m mean) value() *float64 {
	if m.count == 0 {
		return nil
	}
	return new(m.sum / float64(m.count))
}

func squaredError(p float64, expected bool) float64 {
	if expected {
		p -= 1
	}
	return p * p
}

func addTokens(total, count *int) *int {
	if total == nil || count == nil {
		return nil
	}
	*total += *count
	return total
}

func addCost(total *float64, count *int, price float64) *float64 {
	if total == nil || price == 0 {
		return total
	}
	if count == nil {
		return nil
	}
	*total += float64(*count) * (price / 1_000_000)
	return total
}

func summarizeTraps(items map[string][]answerRow, targets int) suspiciousMetrics {
	m := suspiciousMetrics{ByTag: make(map[string]trapMetrics)}
	for _, rows := range items {
		flagged := isSuspicious(rows, targets)
		m.trapMetrics.record(flagged)
		for tag := range uniqueTags(rows[0].Tags) {
			tagged := m.ByTag[tag]
			tagged.record(flagged)
			m.ByTag[tag] = tagged
		}
	}
	m.Rate = rate(m.Flagged, m.Total)
	for tag, tagged := range m.ByTag {
		tagged.Rate = rate(tagged.Flagged, tagged.Total)
		m.ByTag[tag] = tagged
	}
	return m
}

func (m *trapMetrics) record(flagged bool) {
	m.Total++
	if flagged {
		m.Flagged++
	}
}

func isSuspicious(rows []answerRow, targets int) bool {
	if len(rows) != targets {
		return false
	}
	var answer string
	seen := make(map[string]bool, targets)
	for i, row := range rows {
		if seen[row.Target] || row.Correct == nil || *row.Correct || *row.Confidence < 0.8 {
			return false
		}
		seen[row.Target] = true
		discrete := row.discreteAnswer()
		if i > 0 && discrete != answer {
			return false
		}
		answer = discrete
	}
	return true
}
