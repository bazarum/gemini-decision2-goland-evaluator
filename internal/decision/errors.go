package decision

import (
	"errors"
	"fmt"
	"time"
)

// Class clasifica un error por lo que hay que hacer con él, no por el proveedor.
type Class string

const (
	ClassInvalid      Class = "invalid"       // petición mal formada: ni reintenta ni cambia de modelo
	ClassAuth         Class = "auth"          // clave ausente o rechazada: error de configuración
	ClassSafety       Class = "safety"        // bloqueo de seguridad (Google): no reintenta
	ClassContext      Class = "context"       // no cabe: pasa al siguiente modelo
	ClassModelMissing Class = "model_missing" // p. ej. 404 de Ollama sin el modelo: siguiente modelo
	ClassRateLimit    Class = "rate_limit"    // 429: reintenta y después siguiente
	ClassOverloaded   Class = "overloaded"    // 529/5xx: reintenta y después siguiente
	ClassNetwork      Class = "network"       // timeout, conexión rechazada: reintenta y después siguiente
)

// Error es el error que devuelven los adaptadores.
type Error struct {
	Class      Class
	Status     int           // estado HTTP, si lo hubo
	Code       string        // código del cuerpo, si lo hubo
	RetryAfter time.Duration // cabecera retry-after, si la hubo
	Err        error
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("decision: %s", e.Class)
	if e.Status != 0 {
		msg += fmt.Sprintf(" (HTTP %d)", e.Status)
	}
	if e.Code != "" {
		msg += " " + e.Code
	}
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// ClassOf devuelve la clase de un error; un error sin clasificar cuenta como network.
func ClassOf(err error) Class {
	var de *Error
	if errors.As(err, &de) {
		return de.Class
	}
	return ClassNetwork
}

// retryable: se reintenta en el mismo modelo.
func (c Class) retryable() bool {
	return c == ClassRateLimit || c == ClassOverloaded || c == ClassNetwork
}

// fallsThrough: agotado o imposible en este modelo, se prueba el siguiente.
func (c Class) fallsThrough() bool {
	return c.retryable() || c == ClassContext || c == ClassModelMissing
}

// ErrAllFailed se devuelve cuando ningún modelo de la lista respondió.
var ErrAllFailed = errors.New("decision: ningún modelo de la lista respondió")
