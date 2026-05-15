package roaster

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/aqylsoft/godepvis/internal/domain"
)

type Provider string

const (
	ProviderAnthropic Provider = "anthropic"
	ProviderOpenAI    Provider = "openai"
	ProviderOllama    Provider = "ollama"
)

const (
	anthropicAPI = "https://api.anthropic.com/v1/messages"
	openaiAPI    = "https://api.openai.com/v1/chat/completions"
	ollamaAPI    = "http://localhost:11434/v1/chat/completions"

	anthropicModel = "claude-haiku-4-5-20251001"
	openaiModel    = "gpt-4o-mini"
	ollamaModel    = "llama3.2" // or mistral, gemma2, etc.

	concurrency = 5
)

type Roaster struct {
	provider Provider
	apiKey   string
	level    domain.SavageLevel
	lang     string
}

func New(provider Provider, apiKey string, level domain.SavageLevel, lang string) *Roaster {
	return &Roaster{provider: provider, apiKey: apiKey, level: level, lang: lang}
}

// DetectProvider checks available providers and returns the first working one
func DetectProvider(anthropicKey, openaiKey string) (Provider, string, error) {
	// 1. Try Anthropic
	if anthropicKey != "" {
		return ProviderAnthropic, anthropicKey, nil
	}

	// 2. Try OpenAI
	if openaiKey != "" {
		return ProviderOpenAI, openaiKey, nil
	}

	// 3. Try Ollama (check if server is running)
	if isOllamaAvailable() {
		return ProviderOllama, "", nil
	}

	return "", "", fmt.Errorf("no LLM provider available")
}

// isOllamaAvailable checks if Ollama server is running
func isOllamaAvailable() bool {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://localhost:11434/api/tags")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

// RoastAll sends all sins to LLM concurrently and returns roasts
func (r *Roaster) RoastAll(ctx context.Context, sins []domain.Sin) ([]domain.Roast, error) {
	sem := make(chan struct{}, concurrency)
	results := make([]domain.Roast, len(sins))

	var wg sync.WaitGroup
	for i, sin := range sins {
		wg.Add(1)
		go func(idx int, s domain.Sin) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			msg, err := r.roastOne(ctx, s)
			if err != nil {
				results[idx] = domain.Roast{Sin: s, Message: "...even the roaster gave up on this one"}
				return
			}
			results[idx] = domain.Roast{Sin: s, Message: msg}
		}(i, sin)
	}
	wg.Wait()
	return results, nil
}

func (r *Roaster) roastOne(ctx context.Context, sin domain.Sin) (string, error) {
	switch r.provider {
	case ProviderAnthropic:
		return r.roastAnthropic(ctx, sin)
	case ProviderOpenAI, ProviderOllama:
		return r.roastOpenAICompatible(ctx, sin)
	default:
		return "", fmt.Errorf("unknown provider: %s", r.provider)
	}
}

func (r *Roaster) roastAnthropic(ctx context.Context, sin domain.Sin) (string, error) {
	body := map[string]any{
		"model":      anthropicModel,
		"max_tokens": 150,
		"system":     r.systemPrompt(),
		"messages": []map[string]string{
			{"role": "user", "content": r.buildPrompt(sin)},
		},
	}

	data, err := json.Marshal(body)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", anthropicAPI, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", r.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("API error: %s", result.Error.Message)
	}
	if len(result.Content) == 0 {
		return "", fmt.Errorf("empty response")
	}
	return strings.TrimSpace(result.Content[0].Text), nil
}

func (r *Roaster) roastOpenAICompatible(ctx context.Context, sin domain.Sin) (string, error) {
	apiURL, model := r.getOpenAIConfig()
	req, err := r.buildOpenAIRequest(ctx, apiURL, model, sin)
	if err != nil {
		return "", err
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	return parseOpenAIResponse(resp)
}

func (r *Roaster) getOpenAIConfig() (string, string) {
	if r.provider == ProviderOllama {
		return ollamaAPI, ollamaModel
	}
	return openaiAPI, openaiModel
}

func (r *Roaster) buildOpenAIRequest(ctx context.Context, apiURL, model string, sin domain.Sin) (*http.Request, error) {
	body := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": r.systemPrompt()},
			{"role": "user", "content": r.buildPrompt(sin)},
		},
		"max_tokens": 150,
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", apiURL, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+r.apiKey)
	}
	return req, nil
}

type openAIResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

func parseOpenAIResponse(resp *http.Response) (string, error) {
	var result openAIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("API error: %s", result.Error.Message)
	}
	if len(result.Choices) == 0 {
		return "", fmt.Errorf("empty response")
	}
	return strings.TrimSpace(result.Choices[0].Message.Content), nil
}

func (r *Roaster) systemPrompt() string {
	lang := "English"
	if r.lang == "ru" {
		lang = "Russian"
	}
	return fmt.Sprintf(`You are a brutally honest senior software engineer doing a code review.
%s
Respond in %s.
Rules:
- ONE sentence only. No more.
- Be specific about what's wrong. No generic advice.
- Be funny and sharp.
- No suggestions, no "you should", no encouragement.
- Pure roast. Pure pain.`, r.level.Instruction(), lang)
}

func (r *Roaster) buildPrompt(sin domain.Sin) string {
	snippet := ""
	if len(sin.Snippet) > 0 {
		snippet = "\n\nCode context:\n```go\n" + strings.Join(sin.Snippet, "\n") + "\n```"
	}
	return fmt.Sprintf("File: %s\nLine: %d\nIssue: %s\nDetails: %s%s\n\nRoast this in one sentence.",
		sin.File, sin.Line, sin.Type, sin.Detail, snippet)
}

// ProviderName returns human-readable provider name
func (p Provider) String() string {
	switch p {
	case ProviderAnthropic:
		return "Claude (Anthropic)"
	case ProviderOpenAI:
		return "GPT (OpenAI)"
	case ProviderOllama:
		return "Ollama (local)"
	default:
		return string(p)
	}
}
