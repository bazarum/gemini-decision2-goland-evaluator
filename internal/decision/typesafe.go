package decision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/juantomas/decision-evaluator/internal/config"
)

type typeSafe struct {
	provider       config.Provider
	maxInputTokens int
}

var typeSafeHTTPClient = &http.Client{
	// Keep the state and credentials on the configured endpoint.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// NewTypeSafe creates the adapter for the TypeSafe SystemOne API.
func NewTypeSafe(provider config.Provider) Provider {
	return newTypeSafe(provider, 0)
}

func newTypeSafe(provider config.Provider, maxInputTokens int) *typeSafe {
	return &typeSafe{provider: provider, maxInputTokens: maxInputTokens}
}

func (p *typeSafe) Decide(ctx context.Context, model string, req Request) (Response, error) {
	body, err := encodeTypeSafeRequest(model, req)
	if err != nil {
		return Response{}, &Error{Class: ClassInvalid, Err: err}
	}
	if p.maxInputTokens > 0 {
		// Estimate one token per four JSON bytes, rounded up. The body includes
		// the shared state, instructions, and criteria for every question.
		estimatedTokens := (len(body)-1)/4 + 1
		if estimatedTokens > p.maxInputTokens {
			return Response{}, &Error{
				Class: ClassContext,
				Err:   fmt.Errorf("estimated System One input of %d tokens exceeds configured limit of %d", estimatedTokens, p.maxInputTokens),
			}
		}
	}

	if p.provider.RequiresAPIKey() && p.provider.APIKeyEnv == "" {
		return Response{}, &Error{Class: ClassAuth, Err: errors.New("missing api_key_env for System One provider")}
	}
	key, err := p.provider.APIKey()
	if err != nil {
		return Response{}, &Error{Class: ClassAuth, Err: err}
	}

	url := strings.TrimRight(p.provider.BaseURL, "/") + "/systemone"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return Response{}, &Error{Class: ClassInvalid, Err: errors.New("cannot construct System One HTTP request")}
	}
	for name, value := range p.provider.Headers {
		httpReq.Header.Set(name, value)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if key != "" {
		httpReq.Header.Set("Authorization", "Bearer "+key)
	}

	httpResp, err := typeSafeHTTPClient.Do(httpReq)
	if err != nil {
		return Response{}, typeSafeTransportError(ctx, 0, 0, "System One HTTP request failed")
	}
	defer httpResp.Body.Close()

	status := httpResp.StatusCode
	retryAfter := parseTypeSafeRetryAfter(httpResp.Header.Get("Retry-After"))
	body, err = io.ReadAll(httpResp.Body)
	if status < 200 || status >= 300 {
		return Response{}, classifyTypeSafeError(status, retryAfter, model, key, body)
	}
	if err != nil {
		return Response{}, typeSafeTransportError(ctx, status, retryAfter, "cannot read System One response")
	}

	response, err := decodeTypeSafeResponse(body, req.Questions)
	if err != nil {
		return Response{}, &Error{Class: ClassInvalid, Status: status, Err: err}
	}
	return response, nil
}

// An ordered object keeps the declaration order when marshaling question and
// option keys. JSON maps would put q10 before q2 and sort the option IDs.
type typeSafeJSONField[V any] struct {
	key   string
	value V
}

type typeSafeJSONObject[V any] []typeSafeJSONField[V]

func (o typeSafeJSONObject[V]) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, field := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(field.key)
		value, err := json.Marshal(field.value)
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

type typeSafeQuestion struct {
	Type         Kind   `json:"type"`
	Instructions string `json:"instructions"`
	Criteria     any    `json:"criteria,omitempty"`
}

func encodeTypeSafeRequest(model string, req Request) ([]byte, error) {
	if strings.TrimSpace(model) == "" {
		return nil, errors.New("missing System One model")
	}
	if len(req.Questions) == 0 {
		return nil, errors.New("System One requires at least one question")
	}

	questions := make(typeSafeJSONObject[typeSafeQuestion], 0, len(req.Questions))
	seen := make(map[string]bool, len(req.Questions))
	for i, q := range req.Questions {
		if strings.TrimSpace(q.ID) == "" || seen[q.ID] {
			return nil, fmt.Errorf("question %d has an empty or duplicate ID", i+1)
		}
		seen[q.ID] = true

		criteria, err := typeSafeCriteria(q)
		if err != nil {
			return nil, fmt.Errorf("question %d: %w", i+1, err)
		}
		questions = append(questions, typeSafeJSONField[typeSafeQuestion]{
			key:   typeSafeQuestionKey(i),
			value: typeSafeQuestion{Type: q.Kind, Instructions: q.Instructions, Criteria: criteria},
		})
	}

	state, err := json.Marshal(req.State)
	if err != nil || (state[0] != '"' && state[0] != '{' && state[0] != '[') {
		return nil, errors.New("System One state must be a JSON string, object or array")
	}
	return json.Marshal(struct {
		Model     string                               `json:"model"`
		State     json.RawMessage                      `json:"state"`
		Questions typeSafeJSONObject[typeSafeQuestion] `json:"questions"`
	}{Model: model, State: state, Questions: questions})
}

func typeSafeQuestionKey(i int) string { return "q" + strconv.Itoa(i) }

func typeSafeCriteria(q Question) (any, error) {
	switch q.Kind {
	case KindNoul:
		if q.True == "" && q.False == "" {
			return nil, nil
		}
		return struct {
			False string `json:"false,omitempty"`
			True  string `json:"true,omitempty"`
		}{False: q.False, True: q.True}, nil
	case KindChoice:
		if len(q.Options) < 2 {
			return nil, errors.New("choice requires at least two options")
		}
		options := make(typeSafeJSONObject[*string], 0, len(q.Options))
		seen := make(map[string]bool, len(q.Options))
		for _, option := range q.Options {
			if strings.TrimSpace(option.ID) == "" || !utf8.ValidString(option.ID) || seen[option.ID] {
				return nil, errors.New("choice has an invalid or duplicate option ID")
			}
			seen[option.ID] = true

			var description *string
			if option.Description != "" {
				description = &option.Description
			}
			options = append(options, typeSafeJSONField[*string]{key: option.ID, value: description})
		}
		return options, nil
	case KindScore:
		if len(q.Levels) < 2 || len(q.Levels) > 10 {
			return nil, errors.New("score requires 2 to 10 levels")
		}
		return q.Levels, nil
	default:
		return nil, errors.New("unsupported question kind")
	}
}

type typeSafeAnswer struct {
	Type          Kind                `json:"type"`
	Noul          *float64            `json:"noul"`
	Probabilities map[string]*float64 `json:"probabilities"`
	Confidence    *float64            `json:"confidence"`
}

func decodeTypeSafeResponse(body []byte, questions []Question) (Response, error) {
	var wire struct {
		Model   string                    `json:"model"`
		Answers map[string]typeSafeAnswer `json:"answers"`
		Usage   struct {
			InputTokens  *int `json:"input_tokens"`
			OutputTokens *int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return Response{}, errors.New("invalid System One response JSON")
	}
	if len(wire.Answers) != len(questions) {
		return Response{}, errors.New("System One response has an unexpected number of answers")
	}

	answers := make(map[string]Answer, len(questions))
	for i, q := range questions {
		key := typeSafeQuestionKey(i)
		wireAnswer, ok := wire.Answers[key]
		if !ok || wireAnswer.Type != q.Kind {
			return Response{}, fmt.Errorf("missing or mismatched System One answer for %s", key)
		}
		answer, err := normalizeTypeSafeAnswer(q, wireAnswer)
		if err != nil {
			return Response{}, fmt.Errorf("System One answer for %s: %w", key, err)
		}
		answers[q.ID] = answer
	}
	return Response{ProviderModel: wire.Model, Usage: reportedUsage(wire.Usage.InputTokens, wire.Usage.OutputTokens), Answers: answers}, nil
}

func normalizeTypeSafeAnswer(q Question, wire typeSafeAnswer) (Answer, error) {
	answer := Answer{Kind: q.Kind, ProviderConfidence: wire.Confidence}
	if q.Kind == KindNoul {
		if !validTypeSafeProbability(wire.Noul) {
			return Answer{}, errors.New("missing or invalid noul probability")
		}
		answer.Noul = *wire.Noul
		answer.Probabilities = map[string]float64{"yes": answer.Noul, "no": 1 - answer.Noul}
		answer.Confidence = NoulConfidence(answer.Noul)
		return answer, nil
	}

	var keys []string
	if q.Kind == KindChoice {
		for _, option := range q.Options {
			keys = append(keys, option.ID)
		}
	} else {
		for i := range q.Levels {
			keys = append(keys, strconv.Itoa(i))
		}
	}
	if len(wire.Probabilities) != len(keys) {
		return Answer{}, errors.New("unexpected number of probabilities")
	}
	answer.Probabilities = make(map[string]float64, len(keys))
	for _, key := range keys {
		p := wire.Probabilities[key]
		if !validTypeSafeProbability(p) {
			return Answer{}, errors.New("missing or invalid probability")
		}
		answer.Probabilities[key] = *p
	}

	if q.Kind == KindChoice {
		answer.Choice, answer.Confidence = ChoiceConfidence(answer.Probabilities, q.Options)
	} else {
		answer.Score, answer.Confidence = ScoreConfidence(answer.Probabilities, len(q.Levels))
	}
	return answer, nil
}

func validTypeSafeProbability(p *float64) bool { return p != nil && *p >= 0 && *p <= 1 }

func typeSafeTransportError(ctx context.Context, status int, retryAfter time.Duration, message string) *Error {
	err := ctx.Err()
	if err == nil {
		err = errors.New(message)
	}
	return &Error{Class: ClassNetwork, Status: status, RetryAfter: retryAfter, Err: err}
}

func classifyTypeSafeError(status int, retryAfter time.Duration, model, key string, body []byte) *Error {
	var envelope struct {
		Detail json.RawMessage `json:"detail"`
		Error  string          `json:"error"`
	}
	_ = json.Unmarshal(body, &envelope)
	code, detail := typeSafeErrorDetail(envelope.Detail)
	message := strings.ToLower(detail + " " + envelope.Error)
	class := ClassInvalid
	switch {
	case code == "max_tokens_exceeded",
		strings.Contains(message, "context tokens for scoring"):
		class = ClassContext
	case (status == http.StatusBadRequest || status == http.StatusNotFound) &&
		typeSafeMissingModel(message, strings.ToLower(model)):
		class = ClassModelMissing
	case strings.Contains(message, "invalid api key"), strings.Contains(message, "insufficient credits"):
		class = ClassAuth
	case status == http.StatusUnauthorized, status == http.StatusPaymentRequired, status == http.StatusForbidden:
		class = ClassAuth
	case status == http.StatusRequestEntityTooLarge:
		class = ClassContext
	case status == http.StatusTooManyRequests:
		class = ClassRateLimit
	case status == http.StatusRequestTimeout, status == 499:
		class = ClassNetwork
	case status >= 500 && status < 600:
		class = ClassOverloaded
	}

	// Provider prose may echo the input or credentials. Preserve the code only.
	if key != "" {
		code = strings.ReplaceAll(code, key, "[redacted]")
	}
	result := &Error{Class: class, Status: status, Code: code}
	if class.retryable() {
		result.RetryAfter = retryAfter
	}
	return result
}

func typeSafeErrorDetail(raw json.RawMessage) (code, message string) {
	var detail struct {
		ErrorType string `json:"error_type"`
		Message   string `json:"message"`
	}
	if json.Unmarshal(raw, &detail) == nil {
		return detail.ErrorType, detail.Message
	}
	var validation []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &validation) == nil {
		for _, entry := range validation {
			if entry.Type != "" {
				return entry.Type, ""
			}
		}
	}
	_ = json.Unmarshal(raw, &message)
	return "", message
}

func typeSafeMissingModel(message, model string) bool {
	if strings.HasPrefix(strings.TrimSpace(message), "unknown model") {
		return true
	}
	for _, name := range []string{model, "'" + model + "'", strconv.Quote(model)} {
		for _, reason := range []string{" not found", " is unavailable", " is not available"} {
			if strings.Contains(message, "model "+name+reason) {
				return true
			}
		}
	}
	return false
}

func parseTypeSafeRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.ParseUint(value, 10, 64); err == nil && seconds <= uint64(math.MaxInt64/time.Second) {
		return time.Duration(seconds) * time.Second
	}
	if date, err := http.ParseTime(value); err == nil {
		return max(0, time.Until(date))
	}
	return 0
}
