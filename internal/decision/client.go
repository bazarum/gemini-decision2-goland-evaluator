package decision

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Target es un modelo ya resuelto desde el catálogo, listo para llamar.
type Target struct {
	Name     string // clave del catálogo ("jev")
	Provider string // clave del proveedor ("typesafe")
	Model    string // id en el proveedor ("jev-1.14.0")
	Impl     Provider
	Timeout  time.Duration
	Retries  int
}

// Attempt registra cada intento, para medir el fallback.
type Attempt struct {
	Model   string        `json:"model"`
	Try     int           `json:"try"`
	Class   Class         `json:"class,omitempty"` // vacío si respondió
	Error   string        `json:"error,omitempty"`
	Latency time.Duration `json:"latency"`
}

// Result es la respuesta final más la traza de intentos.
type Result struct {
	Response Response  `json:"response"`
	Attempts []Attempt `json:"attempts"`
}

// FellBack indica si respondió un modelo distinto del primero de la lista.
func (r Result) FellBack(first string) bool { return r.Response.Model != first }

// Backoff calcula la espera antes del reintento n (desde 1). Sustituible en tests.
type Backoff func(try int, retryAfter time.Duration) time.Duration

// DefaultBackoff: retry-after si viene; si no 500ms, 1s, 2s... con tope de 10s.
func DefaultBackoff(try int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return retryAfter
	}
	d := 500 * time.Millisecond << (try - 1)
	if d > 10*time.Second {
		d = 10 * time.Second
	}
	return d
}

// Chain aplica el fallback simple sobre una lista ordenada de modelos:
//
//  1. Prueba el primer modelo. Si responde, termina.
//  2. Errores rate_limit, overloaded o network: reintenta en el mismo modelo
//     hasta Retries veces con espera; agotados, pasa al siguiente.
//  3. Errores context o model_missing: pasa al siguiente sin reintentar.
//  4. Errores invalid, auth o safety: para en seco; otro modelo no lo arreglaría.
//  5. Si se acaba la lista: ErrAllFailed con la traza.
//
// La respuesta es de un solo modelo: todas las preguntas las contesta el mismo.
// La política local/nube ya la garantizó la validación del catálogo.
type Chain struct {
	Targets []Target
	Backoff Backoff
}

func (c Chain) Decide(ctx context.Context, req Request) (Result, error) {
	if len(c.Targets) == 0 {
		return Result{}, fmt.Errorf("decision: lista de modelos vacía")
	}
	backoff := c.Backoff
	if backoff == nil {
		backoff = DefaultBackoff
	}
	var res Result
	var lastErr error
	for _, t := range c.Targets {
		for try := 0; try <= t.Retries; try++ {
			if try > 0 {
				var de *Error
				var ra time.Duration
				if errors.As(lastErr, &de) {
					ra = de.RetryAfter
				}
				select {
				case <-ctx.Done():
					return res, ctx.Err()
				case <-time.After(backoff(try, ra)):
				}
			}
			resp, err := call(ctx, t, req)
			a := Attempt{Model: t.Name, Try: try, Latency: resp.Latency}
			if err == nil {
				res.Attempts = append(res.Attempts, a)
				resp.Model, resp.Provider = t.Name, t.Provider
				res.Response = resp
				return res, nil
			}
			cls := ClassOf(err)
			a.Class, a.Error = cls, err.Error()
			res.Attempts = append(res.Attempts, a)
			lastErr = err
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			if !cls.fallsThrough() {
				return res, err // invalid, auth, safety: no se cambia de modelo
			}
			if !cls.retryable() {
				break // context, model_missing: siguiente modelo
			}
		}
	}
	return res, fmt.Errorf("%w: %w", ErrAllFailed, lastErr)
}

func call(ctx context.Context, t Target, req Request) (Response, error) {
	if t.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, t.Timeout)
		defer cancel()
	}
	start := time.Now()
	resp, err := t.Impl.Decide(ctx, t.Model, req)
	resp.Latency = time.Since(start)
	return resp, err
}
