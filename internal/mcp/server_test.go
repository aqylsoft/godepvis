package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/aqylsoft/godepvis/internal/collector"
	"github.com/aqylsoft/godepvis/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAnalyzeParams(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantPath string
		wantMax  int
	}{
		{"empty", "", ".", 20},
		{"with path", `{"path": "/foo/bar"}`, "/foo/bar", 20},
		{"with max", `{"max_issues": 10}`, ".", 10},
		{"with both", `{"path": "/test", "max_issues": 5}`, "/test", 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := parseAnalyzeParams(json.RawMessage(tt.input))
			assert.Equal(t, tt.wantPath, params.Path)
			assert.Equal(t, tt.wantMax, params.MaxIssues)
		})
	}
}

func TestResolvePath(t *testing.T) {
	abs := resolvePath("/absolute/path")
	assert.Equal(t, "/absolute/path", abs)

	rel := resolvePath("relative")
	cwd, err := os.Getwd()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(cwd, "relative"), rel)
}

func TestAnalyzeAllFiles(t *testing.T) {
	files := []*collector.File{
		{Path: "test1.go", Content: []byte("package foo"), Lines: []string{"package foo"}},
		{Path: "test2.go", Content: []byte("package foo"), Lines: []string{"package foo"}},
	}

	sins := analyzeAllFiles(files)
	assert.Empty(t, sins)
}

func TestFormatSinsOutput(t *testing.T) {
	sins := []domain.Sin{
		{File: "test.go", Line: 10, Type: domain.SinHugeFunction, Detail: "too long"},
	}

	output := formatSinsOutput(sins, 5)

	assert.Contains(t, output, "Found 1 issues in 5 files")
	assert.Contains(t, output, "test.go:10")
	assert.Contains(t, output, "huge_function")
}

func TestFormatSinsOutputEmpty(t *testing.T) {
	output := formatSinsOutput(nil, 10)
	assert.Contains(t, output, "Found 0 issues")
}

func TestNewServer(t *testing.T) {
	server := NewServer()
	require.NotNil(t, server)
}

func TestToolsDefinition(t *testing.T) {
	tools := []Tool{
		{
			Name:        "analyze_code",
			Description: "Analyze Go code",
			InputSchema: InputSchema{Type: "object", Properties: map[string]Property{}},
		},
	}

	assert.Equal(t, "analyze_code", tools[0].Name)
	assert.Equal(t, "object", tools[0].InputSchema.Type)
}

func TestInitializeResult(t *testing.T) {
	result := InitializeResult{
		ProtocolVersion: "2024-11-05",
		ServerInfo:      ServerInfo{Name: "godepvis", Version: "1.0.0"},
		Capabilities:    Capabilities{Tools: &ToolsCapability{}},
	}

	assert.Equal(t, "2024-11-05", result.ProtocolVersion)
	assert.Equal(t, "godepvis", result.ServerInfo.Name)
	assert.NotNil(t, result.Capabilities.Tools)
}

func TestErrorStruct(t *testing.T) {
	err := Error{Code: -32600, Message: "Invalid Request"}
	assert.Equal(t, -32600, err.Code)
	assert.Equal(t, "Invalid Request", err.Message)
}

func TestResponseStruct(t *testing.T) {
	resp := Response{
		JSONRPC: "2.0",
		ID:      1,
		Result:  "test",
	}

	data, err := json.Marshal(resp)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"jsonrpc":"2.0"`)
}
