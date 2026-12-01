package intelligence

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrLLM = errors.New("llm gateway error")

// JSONCompleter is the only LLM surface the intelligence layer accepts. It
// returns text that must still be parsed, validated and cited; the model
// itself never receives write credentials or a database handle.
type JSONCompleter interface {
	CompleteJSON(ctx context.Context, system, user string, schemaHint string) (json.RawMessage, error)
}

// HTTPCompleter speaks the OpenAI-compatible chat-completions protocol. It is
// deliberately provider-neutral: any local or hosted endpoint that implements
// the same JSON contract can be used.
type HTTPCompleter struct {
	Endpoint string
	Model    string
	APIKey   string
	Client   *http.Client
}

func NewHTTPCompleter(endpoint, model, apiKey string) (*HTTPCompleter, error) {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("%w: endpoint is invalid", ErrLLM)
	}
	if u.Scheme != "https" && !isLoopbackHost(u.Hostname()) {
		return nil, fmt.Errorf("%w: endpoint must be https outside loopback", ErrLLM)
	}
	if strings.TrimSpace(model) == "" {
		return nil, fmt.Errorf("%w: model is required", ErrLLM)
	}
	return &HTTPCompleter{Endpoint: u.String(), Model: model, APIKey: apiKey, Client: &http.Client{Timeout: 20 * time.Second}}, nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model          string            `json:"model"`
	Messages       []chatMessage     `json:"messages"`
	Temperature    float64           `json:"temperature"`
	ResponseFormat map[string]string `json:"response_format,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

func (c *HTTPCompleter) CompleteJSON(ctx context.Context, system, user, schemaHint string) (json.RawMessage, error) {
	if strings.TrimSpace(system) == "" || strings.TrimSpace(user) == "" {
		return nil, fmt.Errorf("%w: system and user prompts are required", ErrLLM)
	}
	payload := chatRequest{
		Model: c.Model, Temperature: 0,
		Messages:       []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: user}},
		ResponseFormat: map[string]string{"type": "json_object"},
	}
	if schemaHint != "" {
		payload.Messages[0].Content += "\nReturn JSON matching: " + schemaHint
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLLM, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: read response: %v", ErrLLM, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: provider returned HTTP %d", ErrLLM, resp.StatusCode)
	}
	var out chatResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("%w: invalid chat response: %v", ErrLLM, err)
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return nil, fmt.Errorf("%w: empty completion", ErrLLM)
	}
	content := strings.TrimSpace(out.Choices[0].Message.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)
	if !json.Valid([]byte(content)) {
		return nil, fmt.Errorf("%w: completion is not valid JSON", ErrLLM)
	}
	return json.RawMessage(content), nil
}

func isLoopbackHost(host string) bool {
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

type llmFact struct {
	Domain     string   `json:"domain"`
	Statement  string   `json:"statement"`
	SourceIDs  []string `json:"source_ids"`
	Confidence int      `json:"confidence"`
}

type llmFacts struct {
	Facts []llmFact `json:"facts"`
}

// UnderstandWithLLM asks a model to extract candidate facts, then runs the
// exact same Understand validation. The model cannot bypass source citation or
// domain validation, and low-confidence facts remain marked as derived.
func UnderstandWithLLM(ctx context.Context, req UnderstandRequest, c JSONCompleter) (*Understanding, error) {
	if c == nil {
		return nil, fmt.Errorf("%w: completer is required", ErrLLM)
	}
	if _, err := GuardSources(req.Sources); err != nil {
		return nil, err
	}
	if _, err := GuardDocuments(req.Documents); err != nil {
		return nil, err
	}
	var docs []string
	for _, d := range req.Documents {
		docs = append(docs, d.ID+": "+d.Text)
	}
	system := "You extract enterprise operating-model facts. Return only JSON. Every fact must cite source_ids that appear in the input. Do not invent facts. Use exactly the nine EOM domains."
	user := "Subject: " + req.Subject + "\nSources:\n" + strings.Join(docs, "\n")
	raw, err := c.CompleteJSON(ctx, system, user, `{"facts":[{"domain":"strategy_model","statement":"...","source_ids":["..."],"confidence":40}]}`)
	if err != nil {
		return nil, err
	}
	var parsed llmFacts
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("%w: parse facts: %v", ErrLLM, err)
	}
	inputs := make([]FactInput, 0, len(parsed.Facts))
	for _, f := range parsed.Facts {
		inputs = append(inputs, FactInput{Domain: f.Domain, Statement: f.Statement, SourceIDs: f.SourceIDs, Confidence: f.Confidence})
	}
	req.Facts = inputs
	req.Documents = nil
	u, err := Understand(req)
	if err != nil {
		return nil, err
	}
	u.DerivedFrom = "llm"
	for i := range u.Facts {
		u.Facts[i].Derived = true
		if u.Facts[i].Confidence > 40 {
			u.Facts[i].Confidence = 40
		}
	}
	return u, nil
}
