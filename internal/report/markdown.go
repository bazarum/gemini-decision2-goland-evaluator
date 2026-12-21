package report

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

type metricRow struct {
	labels []string
	metrics
}

func renderMarkdown(summary runSummary, targets []string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# Evaluation report for %s\n", markdownCell(summary.Run.Name))
	var overall, tags []metricRow
	for _, target := range targets {
		m := summary.Targets[target]
		overall = append(overall, metricRow{[]string{target}, m.metrics})
		for _, tag := range slices.Sorted(maps.Keys(m.ByTag)) {
			tags = append(tags, metricRow{[]string{target, tag}, m.ByTag[tag]})
		}
	}
	writeMetricTables(&out, "##", []string{"Target"}, overall)
	writeTable(&out, "## Trap cases", []string{"Scope", "Suspicious flagged", "Total", "Detection rate"}, func(add func(...string)) {
		writeTrap := func(scope string, m trapMetrics) {
			add(scope, fmt.Sprint(m.Flagged), fmt.Sprint(m.Total), percentage(m.Rate))
		}
		writeTrap("Overall", summary.Suspicious.trapMetrics)
		for _, tag := range slices.Sorted(maps.Keys(summary.Suspicious.ByTag)) {
			writeTrap(tag, summary.Suspicious.ByTag[tag])
		}
	})
	var falsePremise [][]string
	for _, target := range targets {
		if m, ok := summary.Targets[target].ByTag["false_premise"]; ok {
			falsePremise = append(falsePremise, []string{target, percentage(m.Accuracy)})
		}
	}
	if len(falsePremise) > 0 {
		writeTable(&out, "### False premise", []string{"Target", "Accuracy"}, func(add func(...string)) {
			for _, row := range falsePremise {
				add(row...)
			}
		})
	}
	if len(tags) > 0 {
		out.WriteString("\n## Tags\n")
		writeMetricTables(&out, "###", []string{"Target", "Tag"}, tags)
	}
	return out.String()
}

func writeMetricTables(out *strings.Builder, heading string, labels []string, rows []metricRow) {
	for _, table := range []struct {
		title   string
		columns []string
		cells   func(metrics, func(...string))
	}{
		{"Target summary", []string{"Total items", "Answered", "Accuracy"}, func(m metrics, add func(...string)) {
			add(fmt.Sprint(m.TotalItems), fmt.Sprint(m.Answered), percentage(m.Accuracy))
		}},
		{"Confidence thresholds", []string{"Threshold", "Coverage", "Accuracy"}, func(m metrics, add func(...string)) {
			for _, point := range m.Thresholds {
				add(fmt.Sprint(point.Threshold), percentage(point.Coverage), percentage(point.Accuracy))
			}
		}},
		{"Calibration and score", []string{"Noul Brier", "Choice Brier", "Score error (levels)"}, func(m metrics, add func(...string)) {
			add(display(m.Brier.Noul, "%g"), display(m.Brier.Choice, "%g"), display(m.ScoreError, "%g"))
		}},
		{"Latency and usage", []string{"p50 (ms)", "p95 (ms)", "Input tokens", "Output tokens", "Cost (EUR)"}, func(m metrics, add func(...string)) {
			add(display(m.Latency.P50, "%d"), display(m.Latency.P95, "%d"), display(m.Tokens.Input, "%d"),
				display(m.Tokens.Output, "%d"), display(m.Cost, "%.6f"))
		}},
		{"Fallback", []string{"Fallback count", "Rate", "Counts by winning model"}, func(m metrics, add func(...string)) {
			add(fmt.Sprint(m.Fallback.Count), percentage(m.Fallback.Rate), displayCounts(m.Fallback.ByModel))
		}},
		{"Errors", []string{"Counts by terminal error class"}, func(m metrics, add func(...string)) {
			add(displayCounts(m.Errors))
		}},
	} {
		writeTable(out, heading+" "+table.title, slices.Concat(labels, table.columns), func(add func(...string)) {
			for _, row := range rows {
				table.cells(row.metrics, func(cells ...string) {
					add(slices.Concat(row.labels, cells)...)
				})
			}
		})
	}
}

func writeTable(out *strings.Builder, title string, columns []string, rows func(func(...string))) {
	fmt.Fprintf(out, "\n%s\n\n| %s |\n|%s\n", title, strings.Join(columns, " | "), strings.Repeat("---|", len(columns)))
	rows(func(cells ...string) {
		for _, cell := range cells {
			fmt.Fprintf(out, "| %s ", markdownCell(cell))
		}
		out.WriteString("|\n")
	})
}

var markdownEscapes = strings.NewReplacer("|", "\\|", "\r", " ", "\n", " ", "<", "&lt;", ">", "&gt;")

func markdownCell(s string) string { return markdownEscapes.Replace(s) }

func percentage(rate *float64) string {
	if rate == nil {
		return "—"
	}
	return fmt.Sprintf("%.2f%%", 100*(*rate))
}

func display[T any](value *T, format string) string {
	if value == nil {
		return "—"
	}
	return fmt.Sprintf(format, *value)
}

func displayCounts[K ~string](counts map[K]int) string {
	if len(counts) == 0 {
		return "None"
	}
	var cells []string
	for _, key := range slices.Sorted(maps.Keys(counts)) {
		cells = append(cells, fmt.Sprintf("%s (%d)", key, counts[key]))
	}
	return strings.Join(cells, ", ")
}
