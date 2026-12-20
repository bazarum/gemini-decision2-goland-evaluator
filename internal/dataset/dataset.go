// Package dataset lee el dataset JSONL: una línea por caso con contexto,
// pregunta cerrada y respuesta esperada.
package dataset

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"

	"github.com/juantomas/decision-evaluator/internal/decision"
)

// Item es una línea del JSONL.
//
//	expected: noul -> "si" | "no"; choice -> id de opción; score -> nombre del nivel.
//	tags: libres; dos con significado para el informe:
//	  "premisa_falsa"    la respuesta correcta es rechazar la premisa (p. ej. opción "no_se_sabe")
//	  "expected_erroneo" expected está mal a propósito: el informe comprueba si se detecta
type Item struct {
	ID       string            `json:"id"`
	Context  string            `json:"context"`
	Question decision.Question `json:"question"`
	Expected string            `json:"expected"`
	Tags     []string          `json:"tags,omitempty"`
	Note     string            `json:"note,omitempty"`
}

var idRE = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

// Load lee y valida todo el fichero; devuelve todos los errores con su línea.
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
			errs = append(errs, fmt.Errorf("línea %d: %w", n, err))
			continue
		}
		if it.Question.ID == "" {
			it.Question.ID = "q"
		}
		if err := it.validate(); err != nil {
			errs = append(errs, fmt.Errorf("línea %d (%s): %w", n, it.ID, err))
		}
		if seen[it.ID] {
			errs = append(errs, fmt.Errorf("línea %d: id %q repetido", n, it.ID))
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
		return errors.New("id inválido (usa [a-z0-9_-]{1,64})")
	}
	if q.Instructions == "" {
		return errors.New("falta question.instructions")
	}
	switch q.Kind {
	case decision.KindNoul:
		if it.Expected != "si" && it.Expected != "no" {
			return errors.New(`noul: expected debe ser "si" o "no"`)
		}
	case decision.KindChoice:
		if len(q.Options) < 2 {
			return errors.New("choice: hacen falta al menos 2 opciones")
		}
		if !hasOption(q.Options, it.Expected) {
			return fmt.Errorf("choice: expected %q no es una opción", it.Expected)
		}
	case decision.KindScore:
		if len(q.Levels) < 2 || len(q.Levels) > 10 {
			return errors.New("score: entre 2 y 10 niveles (límite común de Jev y Ollama)")
		}
		if LevelIndex(q.Levels, it.Expected) < 0 {
			return fmt.Errorf("score: expected %q no es un nivel", it.Expected)
		}
	default:
		return fmt.Errorf("kind %q no soportado (noul, choice, score)", q.Kind)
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

// LevelIndex devuelve la posición de un nivel o -1.
func LevelIndex(levels []string, name string) int {
	for i, l := range levels {
		if l == name {
			return i
		}
	}
	return -1
}
