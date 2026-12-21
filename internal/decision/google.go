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
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/juantomas/decision-evaluator/internal/config"
)

type google struct {
	provider config.Provider
}

var googleHTTPClient = &http.Client{
	// The request body and API key belong on the configured endpoint.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// NewGoogle creates the adapter for the Google Decisions API.
func NewGoogle(provider config.Provider) Provider {
	return &google{provider: provider}
}

func (p *google) Decide(ctx context.Context, model string, req Request) (Response, error) {
	key, err := p.provider.APIKey()
	if err != nil {
		return Response{}, &Error{Class: ClassAuth, Err: err}
	}
	if key == "" {
		return Response{}, &Error{Class: ClassAuth, Err: errors.New("missing api_key_env for Google Decisions provider")}
	}

	body, err := encodeGoogleRequest(model, req)
	if err != nil {
		return Response{}, &Error{Class: ClassInvalid, Err: err}
	}
	base, err := url.Parse(p.provider.BaseURL)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return Response{}, &Error{Class: ClassInvalid, Err: errors.New("invalid Google Decisions base_url")}
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base.JoinPath("decisions").String(), bytes.NewReader(body))
	if err != nil {
		return Response{}, &Error{Class: ClassInvalid, Err: errors.New("cannot construct Google Decisions HTTP request")}
	}
	for name, value := range p.provider.Headers {
		httpReq.Header.Set(name, value)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", key)

	httpResp, err := googleHTTPClient.Do(httpReq)
	if err != nil {
		return Response{}, typeSafeTransportError(ctx, 0, 0, "Google Decisions HTTP request failed")
	}
	defer httpResp.Body.Close()

	status := httpResp.StatusCode
	retryAfter := parseTypeSafeRetryAfter(httpResp.Header.Get("Retry-After"))
	body, err = io.ReadAll(httpResp.Body)
	if status < 200 || status >= 300 {
		return Response{}, classifyGoogleError(status, retryAfter, model, key, body)
	}
	if err != nil {
		return Response{}, typeSafeTransportError(ctx, status, retryAfter, "cannot read Google Decisions response")
	}

	response, err := decodeGoogleResponse(body, req.Questions)
	if err != nil {
		return Response{}, &Error{Class: ClassInvalid, Status: status, Err: err}
	}
	return response, nil
}

// The question object has the same shape and positional keys as System One.
func encodeGoogleRequest(model string, req Request) ([]byte, error) {
	if strings.TrimSpace(model) == "" {
		return nil, errors.New("missing Google Decisions model")
	}
	if len(req.Questions) == 0 {
		return nil, errors.New("Google Decisions requires at least one question")
	}
	questions := make(typeSafeJSONObject[typeSafeQuestion], 0, len(req.Questions))
	seen := make(map[string]bool, len(req.Questions))
	for i, q := range req.Questions {
		if strings.TrimSpace(q.ID) == "" || seen[q.ID] {
			return nil, fmt.Errorf("question %d has an empty or duplicate ID", i+1)
		}
		seen[q.ID] = true
		criteria, err := googleCriteria(q)
		if err != nil {
			return nil, fmt.Errorf("question %d: %w", i+1, err)
		}
		questions = append(questions, typeSafeJSONField[typeSafeQuestion]{
			key:   typeSafeQuestionKey(i),
			value: typeSafeQuestion{Type: q.Kind, Instructions: q.Instructions, Criteria: criteria},
		})
	}

	state, err := json.Marshal(req.State)
	if err != nil {
		return nil, errors.New("cannot encode Google Decisions state as JSON")
	}
	input := string(state)
	switch state[0] {
	case '"':
		// A string state goes on the wire as plain text. Objects and arrays
		// stay encoded as JSON text within Google's string input.
		if err := json.Unmarshal(state, &input); err != nil {
			return nil, errors.New("cannot decode Google Decisions string state")
		}
	case '{', '[':
	default:
		return nil, errors.New("Google Decisions state must be a JSON string, object or array")
	}
	return json.Marshal(struct {
		Model     string                               `json:"model"`
		Input     string                               `json:"input"`
		Questions typeSafeJSONObject[typeSafeQuestion] `json:"questions"`
	}{Model: model, Input: input, Questions: questions})
}

func googleCriteria(q Question) (any, error) {
	switch q.Kind {
	case KindNoul:
		if q.True == "" && q.False == "" {
			return nil, nil
		}
		return struct {
			True  string `json:"true_description,omitempty"`
			False string `json:"false_description,omitempty"`
		}{True: q.True, False: q.False}, nil
	case KindChoice:
		if len(q.Options) < 2 {
			return nil, errors.New("choice requires at least two options")
		}
		options := make(typeSafeJSONObject[string], 0, len(q.Options))
		seen := make(map[string]bool, len(q.Options))
		for _, option := range q.Options {
			if strings.TrimSpace(option.ID) == "" || !utf8.ValidString(option.ID) || seen[option.ID] {
				return nil, errors.New("choice has an invalid or duplicate option ID")
			}
			seen[option.ID] = true
			options = append(options, typeSafeJSONField[string]{key: option.ID, value: option.Description})
		}
		return options, nil
	default:
		// Score has the same criteria (and limits) in both adapters.
		return typeSafeCriteria(q)
	}
}

func decodeGoogleResponse(body []byte, questions []Question) (Response, error) {
	var wire struct {
		Model        string                    `json:"model"`
		ModelVersion string                    `json:"modelVersion"`
		Answers      map[string]typeSafeAnswer `json:"answers"`
		Usage        struct {
			InputTokens  int `json:"total_input_tokens"`
			OutputTokens int `json:"total_output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return Response{}, errors.New("invalid Google Decisions response JSON")
	}
	if len(wire.Answers) != len(questions) {
		return Response{}, errors.New("Google Decisions response has an unexpected number of answers")
	}

	answers := make(map[string]Answer, len(questions))
	for i, q := range questions {
		key := typeSafeQuestionKey(i)
		wireAnswer, ok := wire.Answers[key]
		if !ok || wireAnswer.Type != q.Kind {
			return Response{}, fmt.Errorf("missing or mismatched Google Decisions answer for %s", key)
		}
		// Both APIs return the same probability fields. Derive the value and
		// confidence consistently even when Google also supplies its own.
		answer, err := normalizeTypeSafeAnswer(q, wireAnswer)
		if err != nil {
			return Response{}, fmt.Errorf("Google Decisions answer for %s: %w", key, err)
		}
		if q.Kind != KindNoul {
			var total float64
			for _, probability := range answer.Probabilities {
				total += probability
			}
			if math.Abs(total-1) > 1e-3 {
				return Response{}, fmt.Errorf("Google Decisions answer for %s: probabilities do not sum to one", key)
			}
		}
		answers[q.ID] = answer
	}

	if wire.ModelVersion == "" {
		wire.ModelVersion = wire.Model
	}
	return Response{
		ProviderModel: wire.ModelVersion,
		Answers:       answers,
		Usage:         Usage{InputTokens: wire.Usage.InputTokens, OutputTokens: wire.Usage.OutputTokens},
	}, nil
}

func classifyGoogleError(status int, retryAfter time.Duration, model, key string, body []byte) *Error {
	var wire struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &wire)
	code := wire.Error.Code
	class := googleErrorClass(status, code, wire.Error.Message, model)
	// Provider messages may echo credentials or evaluation input.
	result := &Error{Class: class, Status: status, Code: strings.ReplaceAll(code, key, "[redacted]")}
	if class.retryable() {
		result.RetryAfter = retryAfter
	}
	return result
}

func googleErrorClass(status int, code, message, model string) Class {
	switch code {
	case "safety", "prohibited_content", "blocklist", "image_safety", "content_blocked":
		if status == http.StatusBadRequest {
			return ClassSafety
		}
	case "authentication", "payment_required", "permission_denied":
		return ClassAuth
	case "model_not_found":
		return ClassModelMissing
	case "rate_limit_exceeded", "quota_exceeded", "too_many_requests":
		return ClassRateLimit
	case "api_error", "service_unavailable", "deadline_exceeded":
		return ClassOverloaded
	}

	message = strings.ToLower(message)
	model = strings.ToLower(model)
	switch {
	case googleContextLimit(message):
		return ClassContext
	case googleModelMissing(message, model):
		return ClassModelMissing
	case googleAuthFailure(message):
		return ClassAuth
	case code == "invalid_request", code == "not_found", code == "parameter_unknown", code == "out_of_range":
		return ClassInvalid
	case status == http.StatusUnauthorized, status == http.StatusPaymentRequired, status == http.StatusForbidden:
		return ClassAuth
	case status == http.StatusRequestEntityTooLarge:
		return ClassContext
	case status == http.StatusTooManyRequests:
		return ClassRateLimit
	case status == http.StatusRequestTimeout:
		return ClassNetwork
	case status >= 500 && status < 600:
		return ClassOverloaded
	default:
		return ClassInvalid
	}
}

var (
	googleTokenCountLimit = regexp.MustCompile(`\b[0-9][0-9,]* tokens?,?\s+but (?:the )?(?:maximum|limit) is [0-9]`)
	googleContextCounts   = regexp.MustCompile(`\bmax(?:imum)? context (?:length|window)(?: size)? is ([0-9][0-9,]*) tokens?\b[.;,]?\s+(?:the )?(?:request|input|prompt) (?:contains|has|uses) ([0-9][0-9,]*) tokens?\b`)
	// Match the exceeded quantity itself. Structural errors can echo a key
	// containing "token" alongside the actual question or option limit.
	googleContextOverflow = regexp.MustCompile(`\b(?:` +
		`too many (?:input )?tokens|` +
		`(?:context (?:length|window)|token (?:count|limit))(?: (?:of )?\(?[0-9][0-9,]*\)?)? (?:is |was |has been )?(?:exceeds?|exceeded|too long|over the limit)|` +
		`exceeds? (?:the )?(?:max(?:imum)? )?(?:context (?:length|window)|(?:input )?token limit|(?:allowed )?(?:number of )?(?:input )?tokens)|` +
		`(?:input|prompt|request) (?:is )?too long for (?:the )?(?:model's )?context (?:length|window)` +
		`)\b`)
)

func googleContextLimit(message string) bool {
	if googleContextOverflow.MatchString(message) || googleTokenCountLimit.MatchString(message) {
		return true
	}
	counts := googleContextCounts.FindStringSubmatch(message)
	if counts == nil {
		return false
	}
	limit, limitErr := strconv.ParseUint(strings.ReplaceAll(counts[1], ",", ""), 10, 64)
	actual, actualErr := strconv.ParseUint(strings.ReplaceAll(counts[2], ",", ""), 10, 64)
	return limitErr == nil && actualErr == nil && actual > limit
}

var googleMissingModelName = regexp.MustCompile(`(?:^|[\s(\[])['"]?([[:alnum:]_./:@-]+)['"]?\s+(?:not found|is not found|was not found|does not exist|is unavailable|is not available)\b`)

func googleModelMissing(message, model string) bool {
	model = strings.TrimPrefix(model, "models/")
	fields := strings.Fields(message)
	if len(fields) >= 3 && fields[0] == "unknown" && strings.TrimSuffix(fields[1], ":") == "model" {
		name := strings.Trim(fields[2], `"'.,`)
		return strings.TrimPrefix(name, "models/") == model
	}
	for _, match := range googleMissingModelName.FindAllStringSubmatch(message, -1) {
		if strings.TrimPrefix(match[1], "models/") == model {
			return true
		}
	}
	return false
}

func googleAuthFailure(message string) bool {
	if strings.Contains(message, "api key") {
		for _, reason := range []string{"invalid", "not valid", "expired", "rejected", "revoked", "blocked"} {
			if strings.Contains(message, reason) {
				return true
			}
		}
	}
	if strings.Contains(message, "billing") {
		for _, reason := range []string{"disabled", "not enabled", "has not been enabled", "enable billing", "billing is required"} {
			if strings.Contains(message, reason) {
				return true
			}
		}
	}
	return false
}
