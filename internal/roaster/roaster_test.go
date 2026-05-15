package roaster

import (
	"testing"

	"github.com/aqylsoft/godepvis/internal/domain"
	"github.com/stretchr/testify/assert"
)

func TestNew(t *testing.T) {
	r := New(ProviderAnthropic, "test-key", domain.LevelNormal, "en")

	assert.NotNil(t, r)
	assert.Equal(t, ProviderAnthropic, r.provider)
	assert.Equal(t, "test-key", r.apiKey)
	assert.Equal(t, domain.LevelNormal, r.level)
	assert.Equal(t, "en", r.lang)
}

func TestProviderConstants(t *testing.T) {
	assert.Equal(t, Provider("anthropic"), ProviderAnthropic)
	assert.Equal(t, Provider("openai"), ProviderOpenAI)
	assert.Equal(t, Provider("ollama"), ProviderOllama)
}

func TestSystemPrompt(t *testing.T) {
	tests := []struct {
		lang     string
		level    domain.SavageLevel
		contains string
	}{
		{"en", domain.LevelGentle, "English"},
		{"ru", domain.LevelNormal, "Russian"},
		{"en", domain.LevelSavage, "ruthless"},
	}

	for _, tt := range tests {
		r := New(ProviderAnthropic, "", tt.level, tt.lang)
		prompt := r.systemPrompt()
		assert.Contains(t, prompt, tt.contains)
	}
}

func TestBuildPrompt(t *testing.T) {
	r := New(ProviderAnthropic, "", domain.LevelNormal, "en")
	sin := domain.Sin{
		File:    "test.go",
		Line:    42,
		Type:    domain.SinHugeFunction,
		Detail:  "func foo is 100 lines",
		Snippet: []string{"func foo() {"},
	}

	prompt := r.buildPrompt(sin)

	assert.Contains(t, prompt, "test.go")
	assert.Contains(t, prompt, "42")
	assert.Contains(t, prompt, "huge_function")
}

func TestGetOpenAIConfig(t *testing.T) {
	tests := []struct {
		provider Provider
		wantAPI  string
		wantModel string
	}{
		{ProviderOpenAI, openaiAPI, openaiModel},
		{ProviderOllama, ollamaAPI, ollamaModel},
	}

	for _, tt := range tests {
		r := New(tt.provider, "", domain.LevelNormal, "en")
		api, model := r.getOpenAIConfig()
		assert.Equal(t, tt.wantAPI, api)
		assert.Equal(t, tt.wantModel, model)
	}
}

func TestDetectProviderWithAnthropicKey(t *testing.T) {
	provider, key, err := DetectProvider("test-anthropic-key", "")
	assert.NoError(t, err)
	assert.Equal(t, ProviderAnthropic, provider)
	assert.Equal(t, "test-anthropic-key", key)
}

func TestDetectProviderWithOpenAIKey(t *testing.T) {
	provider, key, err := DetectProvider("", "test-openai-key")
	assert.NoError(t, err)
	assert.Equal(t, ProviderOpenAI, provider)
	assert.Equal(t, "test-openai-key", key)
}
