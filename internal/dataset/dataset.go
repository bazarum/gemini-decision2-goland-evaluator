// Package dataset reads the JSONL dataset: one case per line with a context,
// a closed question and the expected answer.
package dataset

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/juantomas/decision-evaluator/internal/decision"
)

// Item is one line of the JSONL file.
//
//	expected: noul -> "yes" | "no"; choice -> option id; score -> level name.
//	tags: free-form; two have a meaning for the report:
//	  "false_premise"  the correct answer rejects the premise (e.g. option "unknown")
//	  "wrong_expected" expected is wrong on purpose: the report checks whether it is detected
type Item struct {
	ID       string            `json:"id"`
	Context  string            `json:"context"`
	Question decision.Question `json:"question"`
	Expected string            `json:"expected"`
	Tags     []string          `json:"tags,omitempty"`
	Note     string            `json:"note,omitempty"`
}

var idRE = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

// Load reads and validates the whole file; it returns every error with its line.
func Load(path string) ([]Item, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var items []Item
	var errs []error
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for n := 1; sc.Scan(); n++ {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var it Item
		dec := json.NewDecoder(bytesReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&it); err != nil {
			errs = append(errs, fmt.Errorf("line %d: %w", n, err))
			continue
		}
		if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
			errs = append(errs, fmt.Errorf("line %d: expected exactly one JSON object", n))
			continue
		}
		if it.Question.ID == "" {
			it.Question.ID = "q"
		}
		if err := it.validate(); err != nil {
			errs = append(errs, fmt.Errorf("line %d (%s): %w", n, it.ID, err))
		}
		if seen[it.ID] {
			errs = append(errs, fmt.Errorf("line %d: duplicate id %q", n, it.ID))
		}
		seen[it.ID] = true
		items = append(items, it)
	}
	if err := sc.Err(); err != nil {
		errs = append(errs, err)
	}
	return items, errors.Join(errs...)
}

func (it Item) validate() error {
	q := it.Question
	if !idRE.MatchString(it.ID) || !idRE.MatchString(q.ID) {
		return errors.New("invalid id (use [a-z0-9_-]{1,64})")
	}
	if q.Instructions == "" {
		return errors.New("missing question.instructions")
	}
	switch q.Kind {
	case decision.KindNoul:
		if it.Expected != "yes" && it.Expected != "no" {
			return errors.New(`noul: expected must be "yes" or "no"`)
		}
	case decision.KindChoice:
		if len(q.Options) < 2 {
			return errors.New("choice: at least 2 options are required")
		}
		if !hasOption(q.Options, it.Expected) {
			return fmt.Errorf("choice: expected %q is not an option", it.Expected)
		}
	case decision.KindScore:
		if len(q.Levels) < 2 || len(q.Levels) > 10 {
			return errors.New("score: 2 to 10 levels (common limit of Jev and Ollama)")
		}
		if LevelIndex(q.Levels, it.Expected) < 0 {
			return fmt.Errorf("score: expected %q is not a level", it.Expected)
		}
	default:
		return fmt.Errorf("unsupported kind %q (noul, choice, score)", q.Kind)
	}
	return nil
}

func hasOption(opts []decision.Option, id string) bool {
	for _, o := range opts {
		if o.ID == id {
			return true
		}
	}
	return false
}

// LevelIndex returns the position of a level, or -1.
func LevelIndex(levels []string, name string) int {
	for i, l := range levels {
		if l == name {
			return i
		}
	}
	return -1
}
