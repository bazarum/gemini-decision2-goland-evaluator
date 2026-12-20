//go:build ignore

// Run this verifier by file so the scripts package can keep its own main.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
)

const tolerance = 1e-9

type object = map[string]any

type attempt struct {
	Model, Outcome string
	Input          *int `json:"input_tokens"`
	Output         *int `json:"output_tokens"`
}

type answer struct {
	Item                    string `json:"item_id"`
	Target, Kind, Expected  string
	Tags                    []string
	Index                   *int `json:"expected_score_index"`
	Noul, Score, Confidence *float64
	Choice, Model           *string
	Probabilities           map[string]float64
	StoredCorrect           json.RawMessage `json:"correct"`
	StoredFallback          json.RawMessage `json:"fallback"`
	Latency                 *int            `json:"latency_ms"`
	Terminal                *string         `json:"terminal_error_class"`
	Attempts                []attempt
}

type run struct {
	Name       string              `json:"name"`
	ID         string              `json:"id"`
	Thresholds []float64           `json:"thresholds"`
	Tolerance  float64             `json:"score_tolerance"`
	Chains     map[string][]string `json:"model_chains"`
	Prices     map[string]struct {
		Input  float64 `json:"input_eur_per_million"`
		Output float64 `json:"output_eur_per_million"`
	} `json:"prices"`
}

type evaluated struct {
	answer
	correct, fallback bool
	discrete          string
	loss              float64
}

func evaluate(a answer, cfg run) evaluated {
	e := evaluated{answer: a}
	pair := fmt.Sprintf("answer for target %q, item %q", a.Target, a.Item)
	if a.Terminal != nil {
		if a.Model != nil || a.Noul != nil || a.Choice != nil || a.Score != nil || a.Confidence != nil || a.Probabilities != nil {
			log.Fatalf("%s has both a terminal failure and a response", pair)
		}
		checkIndicators(pair, a, "null", "null")
		return e
	}
	if a.Model == nil || a.Confidence == nil || a.Probabilities == nil {
		log.Fatalf("%s is missing normalized response fields", pair)
	}
	if !slices.Contains(cfg.Chains[a.Target], *a.Model) {
		log.Fatalf("%s uses model %q outside its chain", pair, *a.Model)
	}
	e.fallback = *a.Model != cfg.Chains[a.Target][0]
	switch a.Kind {
	case "noul":
		if a.Noul == nil || a.Choice != nil || a.Score != nil || a.Index != nil || (a.Expected != "yes" && a.Expected != "no") {
			log.Fatalf("%s has invalid noul fields", pair)
		}
		e.discrete = "no"
		if *a.Noul >= 0.5 {
			e.discrete = "yes"
		}
		delta := *a.Noul
		if a.Expected == "yes" {
			delta--
		}
		e.loss = delta * delta
		e.correct = e.discrete == a.Expected
	case "choice":
		if a.Choice == nil || a.Noul != nil || a.Score != nil || a.Index != nil {
			log.Fatalf("%s has invalid choice fields", pair)
		}
		if _, ok := a.Probabilities[a.Expected]; !ok {
			log.Fatalf("%s lacks a probability for expected option %q", pair, a.Expected)
		}
		e.discrete = *a.Choice
		for _, option := range slices.Sorted(maps.Keys(a.Probabilities)) {
			probability := a.Probabilities[option]
			if option == a.Expected {
				probability--
			}
			e.loss += probability * probability
		}
		e.correct = e.discrete == a.Expected
	case "score":
		if a.Score == nil || a.Index == nil || *a.Index < 0 || a.Noul != nil || a.Choice != nil {
			log.Fatalf("%s has invalid score fields", pair)
		}
		e.loss = math.Abs(*a.Score - float64(*a.Index))
		e.correct = e.loss <= cfg.Tolerance
		// Round to the nearest level, choosing the lower level on a tie.
		e.discrete = strconv.Itoa(int(math.Ceil(*a.Score - 0.5)))
	default:
		log.Fatalf("%s has unknown kind %q", pair, a.Kind)
	}
	checkIndicators(pair, a, strconv.FormatBool(e.correct), strconv.FormatBool(e.fallback))
	return e
}

func checkIndicators(pair string, a answer, correct, fallback string) {
	if string(a.StoredCorrect) != correct {
		log.Fatalf("%s.correct: computed %s, stored %q", pair, correct, a.StoredCorrect)
	}
	if string(a.StoredFallback) != fallback {
		log.Fatalf("%s.fallback: computed %s, stored %q", pair, fallback, a.StoredFallback)
	}
}

func ratio(numerator float64, denominator int) any {
	if denominator == 0 {
		return nil
	}
	return numerator / float64(denominator)
}

type usage struct {
	total   int
	unknown bool
}

func (u *usage) add(tokens *int, price float64) (float64, bool) {
	if tokens == nil {
		u.unknown = true
		return 0, price > 0
	}
	u.total += *tokens
	return float64(*tokens) * price / 1_000_000, false
}

func (u usage) value() any {
	if u.unknown {
		return nil
	}
	return u.total
}

func metrics(rows []evaluated, cfg run) object {
	var answered, correct, fallback int
	var latencies []int
	var input, output usage
	var cost float64
	var unknownCost bool
	losses := map[string]float64{}
	observations := map[string]int{}
	winners, errors := map[string]int{}, map[string]int{}
	covered := make([]int, len(cfg.Thresholds))
	coveredCorrect := make([]int, len(cfg.Thresholds))
	for _, e := range rows {
		if e.Latency != nil {
			latencies = append(latencies, *e.Latency)
		}
		if e.Terminal != nil {
			errors[*e.Terminal]++
		} else {
			answered++
			if e.correct {
				correct++
			}
			if e.fallback {
				fallback++
				winners[*e.Model]++
			}
			losses[e.Kind] += e.loss
			observations[e.Kind]++
			for i, threshold := range cfg.Thresholds {
				if *e.Confidence >= threshold {
					covered[i]++
					if e.correct {
						coveredCorrect[i]++
					}
				}
			}
		}
		for _, a := range e.Attempts {
			if a.Outcome != "answered" {
				continue
			}
			price, ok := cfg.Prices[a.Model]
			if !ok {
				log.Fatalf("missing price for %s", a.Model)
			}
			inCost, inUnknown := input.add(a.Input, price.Input)
			outCost, outUnknown := output.add(a.Output, price.Output)
			cost += inCost + outCost
			unknownCost = unknownCost || inUnknown || outUnknown
		}
	}
	thresholds := make([]any, len(cfg.Thresholds))
	for i, threshold := range cfg.Thresholds {
		thresholds[i] = object{"threshold": threshold, "coverage": ratio(float64(covered[i]), answered), "accuracy": ratio(float64(coveredCorrect[i]), covered[i])}
	}
	slices.Sort(latencies)
	percentile := func(p int) any {
		n := len(latencies)
		if n == 0 {
			return nil
		}
		return latencies[(p*n+99)/100-1]
	}
	var costValue any = cost
	if unknownCost {
		costValue = nil
	}
	return object{
		"total_items": len(rows), "answered": answered, "accuracy": ratio(float64(correct), answered),
		"thresholds":  thresholds,
		"brier":       object{"noul": ratio(losses["noul"], observations["noul"]), "choice": ratio(losses["choice"], observations["choice"])},
		"score_error": ratio(losses["score"], observations["score"]),
		"latency_ms":  object{"p50": percentile(50), "p95": percentile(95)},
		"tokens":      object{"input": input.value(), "output": output.value()}, "cost_eur": costValue,
		"fallback": object{"count": fallback, "rate": ratio(float64(fallback), answered), "by_model": winners},
		"errors":   errors,
	}
}

type traps struct{ flagged, total int }

func (t *traps) add(flag bool) {
	t.total++
	if flag {
		t.flagged++
	}
}

func (t traps) value() object {
	return object{"flagged": t.flagged, "total": t.total, "detection_rate": ratio(float64(t.flagged), t.total)}
}

func recompute(rows []answer, cfg run) object {
	byTarget := map[string][]evaluated{}
	byItem := map[string]map[string]evaluated{}
	itemTags := map[string][]string{}
	for _, row := range rows {
		if len(cfg.Chains[row.Target]) == 0 {
			log.Fatalf("unknown target %s", row.Target)
		}
		e := evaluate(row, cfg)
		byTarget[row.Target] = append(byTarget[row.Target], e)
		if byItem[row.Item] == nil {
			byItem[row.Item] = map[string]evaluated{}
			itemTags[row.Item] = row.Tags
		}
		if _, duplicate := byItem[row.Item][row.Target]; duplicate {
			log.Fatalf("duplicate pair %s/%s", row.Target, row.Item)
		}
		byItem[row.Item][row.Target] = e
	}
	targets := object{}
	for name := range cfg.Chains {
		group := byTarget[name]
		target := metrics(group, cfg)
		tagGroups := map[string][]evaluated{}
		for _, e := range group {
			for _, tag := range uniqueTags(e.Tags) {
				tagGroups[tag] = append(tagGroups[tag], e)
			}
		}
		byTag := object{}
		for tag, rows := range tagGroups {
			byTag[tag] = metrics(rows, cfg)
		}
		target["by_tag"] = byTag
		targets[name] = target
	}
	var overall traps
	tagTraps := map[string]*traps{}
	for item, observations := range byItem {
		if !slices.Contains(itemTags[item], "wrong_expected") {
			continue
		}
		agreed, haveAnswer, flag := "", false, true
		for name := range cfg.Chains {
			e, ok := observations[name]
			if !ok || e.Terminal != nil || e.correct || *e.Confidence < 0.8 || (haveAnswer && e.discrete != agreed) {
				flag = false
				break
			}
			agreed, haveAnswer = e.discrete, true
		}
		overall.add(flag)
		for _, tag := range uniqueTags(itemTags[item]) {
			if tagTraps[tag] == nil {
				tagTraps[tag] = &traps{}
			}
			tagTraps[tag].add(flag)
		}
	}
	suspicious := overall.value()
	byTag := object{}
	for tag, counts := range tagTraps {
		byTag[tag] = counts.value()
	}
	suspicious["by_tag"] = byTag
	return object{"targets": targets, "suspicious": suspicious}
}

func uniqueTags(tags []string) []string {
	tags = slices.Clone(tags)
	slices.Sort(tags)
	return slices.Compact(tags)
}

type difference struct {
	path             string
	actual, expected any
}

func decode(data []byte, destination any) {
	if !json.Valid(data) {
		log.Fatal("invalid JSON in Complete example")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(destination); err != nil {
		log.Fatal(err)
	}
}

func compare(path string, actual, expected any, count *int, differences *[]difference) {
	if counts, ok := actual.(map[string]int); ok {
		fields := make(object, len(counts))
		for key, value := range counts {
			fields[key] = value
		}
		actual = fields
	}
	(*count)++
	switch a := actual.(type) {
	case object:
		if b, ok := expected.(object); ok {
			for _, key := range slices.Sorted(maps.Keys(a)) {
				value := a[key]
				if want, present := b[key]; present {
					compare(path+"."+key, value, want, count, differences)
				} else {
					*differences = append(*differences, difference{path + "." + key, value, "<missing>"})
				}
			}
			for _, key := range slices.Sorted(maps.Keys(b)) {
				if _, present := a[key]; !present {
					*differences = append(*differences, difference{path + "." + key, "<missing>", b[key]})
				}
			}
			return
		}
	case []any:
		if b, ok := expected.([]any); ok && len(a) == len(b) {
			for i, value := range a {
				compare(fmt.Sprintf("%s[%d]", path, i), value, b[i], count, differences)
			}
			return
		}
	case int:
		if b, ok := expected.(json.Number); ok {
			if value, err := b.Int64(); err == nil && int64(a) == value {
				return
			}
		}
	case json.Number:
		// Run metadata contains only fractional numeric fields.
		if value, err := a.Float64(); err == nil && withinTolerance(value, expected) {
			return
		}
	case float64:
		if withinTolerance(a, expected) {
			return
		}
	case string:
		if value, ok := expected.(string); ok && a == value {
			return
		}
	case bool:
		if value, ok := expected.(bool); ok && a == value {
			return
		}
	case nil:
		if expected == nil {
			return
		}
	}
	*differences = append(*differences, difference{path, actual, expected})
}

func withinTolerance(computed float64, expected any) bool {
	number, ok := expected.(json.Number)
	if !ok {
		return false
	}
	value, err := number.Float64()
	return err == nil && math.Abs(computed-value) <= tolerance
}

func extractExample(document []byte) []byte {
	lines := bytes.Split(bytes.ReplaceAll(document, []byte("\r\n"), []byte("\n")), []byte("\n"))
	inSection := false
	start := -1
	for i, line := range lines {
		line = bytes.TrimSpace(line)
		switch {
		case !inSection:
			inSection = bytes.Equal(line, []byte("## Complete example"))
		case start >= 0:
			if bytes.Equal(line, []byte("```")) {
				return bytes.Join(lines[start:i], []byte("\n"))
			}
		case bytes.Equal(line, []byte("```json")):
			start = i + 1
		case bytes.HasPrefix(line, []byte("## ")) || bytes.HasPrefix(line, []byte("# ")):
			return nil
		}
	}
	return nil
}

func printDifferences(differences []difference) {
	for _, d := range differences {
		fmt.Fprintf(os.Stderr, "  %s: computed %v, expected %v\n", d.path, d.actual, d.expected)
	}
}

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "Usage: go run ./scripts/verify-metrics-example.go <Markdown path>")
		os.Exit(2)
	}
	document, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	example := extractExample(document)
	if example == nil {
		log.Fatal("missing fenced JSON in Complete example")
	}

	var bundle struct {
		Answers []answer
		Summary json.RawMessage
	}
	decode(example, &bundle)
	if bundle.Answers == nil {
		log.Fatal("Complete example requires an answers array")
	}
	var metadata struct {
		Schema int `json:"schema_version"`
		Run    run
	}
	decode(bundle.Summary, &metadata)
	if metadata.Schema != 1 {
		log.Fatalf("unsupported schema_version %d", metadata.Schema)
	}
	for target, chain := range metadata.Run.Chains {
		if len(chain) == 0 {
			log.Fatalf("target %q has an empty model chain", target)
		}
		for _, model := range chain {
			if _, ok := metadata.Run.Prices[model]; !ok {
				log.Fatalf("missing price for model %q", model)
			}
		}
	}
	var expected object
	decode(bundle.Summary, &expected)

	calculated := recompute(bundle.Answers, metadata.Run)
	calculated["schema_version"] = metadata.Schema
	runJSON, err := json.Marshal(metadata.Run)
	if err != nil {
		log.Fatal(err)
	}
	var runFields object
	decode(runJSON, &runFields)
	calculated["run"] = runFields

	var count int
	var differences []difference
	compare("summary", calculated, expected, &count, &differences)
	fmt.Printf("Original: %d rows, %d summary paths compared, %d discrepancies (absolute tolerance 1e-9).\n",
		len(bundle.Answers), count, len(differences))
	if len(differences) != 0 {
		printDifferences(differences)
		os.Exit(1)
	}

	// Mutate the expectation and reuse the same independently computed result.
	targets := expected["targets"].(object)
	target, ok := targets["a"].(object)
	if !ok {
		log.Fatal("the accuracy mutation requires target a")
	}
	target["accuracy"] = json.Number("0")
	count = 0
	compare("summary", calculated, expected, &count, &differences)

	const mutationPath = "summary.targets.a.accuracy"
	if len(differences) != 1 || differences[0].path != mutationPath ||
		differences[0].actual != float64(2)/3 || differences[0].expected != json.Number("0") {
		printDifferences(differences)
		log.Fatalf("mutation must produce exactly one discrepancy at %s (computed 0.6666666666666666, expected 0)", mutationPath)
	}
	d := differences[0]
	fmt.Printf("In-memory mutation: %s is the only discrepancy (computed %v, expected %v).\n", d.path, d.actual, d.expected)
}
