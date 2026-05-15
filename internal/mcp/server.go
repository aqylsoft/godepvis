package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aqylsoft/godepvis/internal/analyzer"
	"github.com/aqylsoft/godepvis/internal/collector"
	"github.com/aqylsoft/godepvis/internal/domain"
)

// Request JSON-RPC 2.0 structures
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type Response struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id"`
	Result  any    `json:"result,omitempty"`
	Error   *Error `json:"error,omitempty"`
}

type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// InitializeResult MCP specific structures
type InitializeResult struct {
	ProtocolVersion string       `json:"protocolVersion"`
	ServerInfo      ServerInfo   `json:"serverInfo"`
	Capabilities    Capabilities `json:"capabilities"`
}

type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type Capabilities struct {
	Tools *ToolsCapability `json:"tools,omitempty"`
}

type ToolsCapability struct{}

type Tool struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema InputSchema `json:"inputSchema"`
}

type InputSchema struct {
	Type       string              `json:"type"`
	Properties map[string]Property `json:"properties"`
	Required   []string            `json:"required,omitempty"`
}

type Property struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

type ToolsListResult struct {
	Tools []Tool `json:"tools"`
}

type ToolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ToolCallResult struct {
	Content []ContentBlock `json:"content"`
	IsError bool           `json:"isError,omitempty"`
}

type ContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Server is the MCP server
type Server struct {
	scanner *bufio.Scanner
	encoder *json.Encoder
}

// NewServer creates a new MCP server
func NewServer() *Server {
	return &Server{
		scanner: bufio.NewScanner(os.Stdin),
		encoder: json.NewEncoder(os.Stdout),
	}
}

// Run starts the MCP server
func (s *Server) Run() error {
	// Increase scanner buffer for large messages
	s.scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	for s.scanner.Scan() {
		line := s.scanner.Text()
		if line == "" {
			continue
		}

		var req Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.sendError(nil, -32700, "Parse error")
			continue
		}

		s.handleRequest(&req)
	}

	return s.scanner.Err()
}

func (s *Server) handleRequest(req *Request) {
	switch req.Method {
	case "initialize":
		s.handleInitialize(req)
	case "initialized":
		// Client acknowledgment, no response needed
	case "tools/list":
		s.handleToolsList(req)
	case "tools/call":
		s.handleToolsCall(req)
	default:
		s.sendError(req.ID, -32601, fmt.Sprintf("Method not found: %s", req.Method))
	}
}

func (s *Server) handleInitialize(req *Request) {
	result := InitializeResult{
		ProtocolVersion: "2024-11-05",
		ServerInfo: ServerInfo{
			Name:    "godepvis",
			Version: "1.0.0",
		},
		Capabilities: Capabilities{
			Tools: &ToolsCapability{},
		},
	}
	s.sendResult(req.ID, result)
}

func (s *Server) handleToolsList(req *Request) {
	tools := []Tool{
		{
			Name:        "analyze_code",
			Description: "Analyze Go code for common issues, code smells, and potential bugs. Returns a list of 'sins' found in the codebase.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"path": {
						Type:        "string",
						Description: "Path to the Go project or file to analyze. Defaults to current directory.",
					},
					"max_issues": {
						Type:        "string",
						Description: "Maximum number of issues to return. Defaults to 20.",
					},
				},
			},
		},
		{
			Name:        "list_sin_types",
			Description: "List all types of code issues (sins) that godepvis can detect, with descriptions.",
			InputSchema: InputSchema{
				Type:       "object",
				Properties: map[string]Property{},
			},
		},
	}

	s.sendResult(req.ID, ToolsListResult{Tools: tools})
}

func (s *Server) handleToolsCall(req *Request) {
	var params ToolCallParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		s.sendError(req.ID, -32602, "Invalid params")
		return
	}

	switch params.Name {
	case "analyze_code":
		s.handleAnalyzeCode(req, params.Arguments)
	case "list_sin_types":
		s.handleListSinTypes(req)
	default:
		s.sendError(req.ID, -32602, fmt.Sprintf("Unknown tool: %s", params.Name))
	}
}

func (s *Server) handleAnalyzeCode(req *Request, args json.RawMessage) {
	params := parseAnalyzeParams(args)
	path := resolvePath(params.Path)

	files, err := collector.Collect(path)
	if err != nil {
		s.sendToolResult(req.ID, fmt.Sprintf("Error collecting files: %v", err), true)
		return
	}

	if len(files) == 0 {
		s.sendToolResult(req.ID, "No .go files found in the specified path.", false)
		return
	}

	allSins := analyzeAllFiles(files)
	if len(allSins) == 0 {
		s.sendToolResult(req.ID, fmt.Sprintf("No issues found in %d files. The code looks clean!", len(files)), false)
		return
	}

	if params.MaxIssues > 0 && len(allSins) > params.MaxIssues {
		allSins = allSins[:params.MaxIssues]
	}

	s.sendToolResult(req.ID, formatSinsOutput(allSins, len(files)), false)
}

type analyzeParams struct {
	Path      string `json:"path"`
	MaxIssues int    `json:"max_issues"`
}

func parseAnalyzeParams(args json.RawMessage) analyzeParams {
	params := analyzeParams{Path: ".", MaxIssues: 20}
	if len(args) > 0 {
		json.Unmarshal(args, &params)
	}
	return params
}

func resolvePath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	if cwd, err := os.Getwd(); err == nil {
		return filepath.Join(cwd, path)
	}
	return path
}

func analyzeAllFiles(files []*collector.File) []domain.Sin {
	seenNoTest := map[string]bool{}
	var allSins []domain.Sin
	for _, f := range files {
		for _, sin := range analyzer.Analyze(f) {
			if sin.Type == domain.SinNoTests {
				if seenNoTest[sin.File] {
					continue
				}
				seenNoTest[sin.File] = true
			}
			allSins = append(allSins, sin)
		}
	}
	return allSins
}

func formatSinsOutput(sins []domain.Sin, fileCount int) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Found %d issues in %d files:\n\n", len(sins), fileCount)

	for _, sin := range sins {
		meta := domain.SinMetaMap[sin.Type]
		fmt.Fprintf(&sb, "%s **%s** `%s:%d`\n", meta.Emoji, sin.Type, sin.File, sin.Line)
		fmt.Fprintf(&sb, "   %s\n", sin.Detail)
		if len(sin.Snippet) > 0 && sin.Snippet[0] != "" {
			fmt.Fprintf(&sb, "   ```go\n   %s\n   ```\n", sin.Snippet[0])
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func (s *Server) handleListSinTypes(req *Request) {
	var sb strings.Builder
	sb.WriteString("# Code Issues Detected by godepvis\n\n")

	for sinType, meta := range domain.SinMetaMap {
		fmt.Fprintf(&sb, "%s **%s** — %s\n", meta.Emoji, sinType, meta.Description)
	}

	s.sendToolResult(req.ID, sb.String(), false)
}

func (s *Server) sendResult(id any, result any) {
	resp := Response{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}
	s.encoder.Encode(resp)
}

func (s *Server) sendError(id any, code int, message string) {
	resp := Response{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &Error{Code: code, Message: message},
	}
	s.encoder.Encode(resp)
}

func (s *Server) sendToolResult(id any, text string, isError bool) {
	result := ToolCallResult{
		Content: []ContentBlock{{Type: "text", Text: text}},
		IsError: isError,
	}
	s.sendResult(id, result)
}
