// Package decision es el contrato normalizado para preguntar a modelos de
// decisión (Jev, Gemini Decision 2, Nimble en Ollama...). Los adaptadores de
// cada API traducen a y desde estos tipos; el resto de la app no sabe qué
// proveedor hay detrás.
package decision

import (
	"context"
	"time"
)

// Kind es el tipo de pregunta, común a todos los proveedores.
type Kind string

const (
	KindNoul   Kind = "noul"   // ¿se cumple? -> P(sí)
	KindChoice Kind = "choice" // ¿cuál de estas opciones? -> opción + distribución
	KindScore  Kind = "score"  // ¿en qué punto de la escala? -> valor fraccionario + distribución
)

// Option es una opción de una pregunta choice. El orden declarado se conserva.
type Option struct {
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
}

// Question es una pregunta cerrada. El id no lo ve el modelo.
type Question struct {
	ID           string   `json:"id"`
	Kind         Kind     `json:"kind"`
	Instructions string   `json:"instructions"`
	True         string   `json:"true,omitempty"`    // noul, criterio opcional
	False        string   `json:"false,omitempty"`   // noul, criterio opcional
	Options      []Option `json:"options,omitempty"` // choice
	Levels       []string `json:"levels,omitempty"`  // score, de menor a mayor
}

// Request agrupa varias preguntas sobre el mismo contexto en una sola llamada.
// Questions es una lista ordenada: la misma petición produce siempre el mismo JSON.
type Request struct {
	State     any        `json:"state"`
	Questions []Question `json:"questions"`
}

// Answer es la respuesta normalizada a una pregunta.
type Answer struct {
	Kind               Kind               `json:"kind"`
	Noul               float64            `json:"noul,omitempty"`   // P(sí)
	Choice             string             `json:"choice,omitempty"` // opción ganadora
	Score              float64            `json:"score,omitempty"`  // media ponderada del índice de nivel
	Probabilities      map[string]float64 `json:"probabilities"`    // distribución completa
	Confidence         float64            `json:"confidence"`       // calculada aquí, igual para todos
	ProviderConfidence *float64           `json:"provider_confidence,omitempty"`
}

// Usage son los tokens que declara el proveedor.
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// Response es la respuesta de un modelo a una Request completa.
type Response struct {
	Model         string            `json:"model"`          // clave del catálogo, p. ej. "jev"
	Provider      string            `json:"provider"`       // clave del proveedor
	ProviderModel string            `json:"provider_model"` // versión real, si el proveedor la devuelve
	Answers       map[string]Answer `json:"answers"`        // por id de pregunta
	Usage         Usage             `json:"usage"`
	Latency       time.Duration     `json:"latency"`
}

// Capabilities son los límites de un modelo, validados antes de llamar.
type Capabilities struct {
	MaxOptions     int
	MaxLevels      int
	MaxQuestions   int
	MaxInputTokens int
}

// Provider es lo que implementa cada adaptador de API.
// model es el identificador del modelo en el proveedor (p. ej. "jev-1.14.0").
type Provider interface {
	Decide(ctx context.Context, model string, req Request) (Response, error)
}
