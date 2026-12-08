// Package mcp exposes the codebase query tool over MCP Streamable HTTP.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"example.com/go-gateway/internal/session"
)

const maxQueryChars = 4000

type queryInput struct {
	Query string `json:"query" jsonschema:"Complete question to answer using the codebase."`
}

// Handler serves an MCP endpoint with one query_codebase tool.
type Handler struct {
	server  http.Handler
	client  session.OpenCodeRunner
	dir     string
	timeout time.Duration
}

// NewHandler binds the query tool to the existing OpenCode session lifecycle.
func NewHandler(client session.OpenCodeRunner, directory string, timeout time.Duration) *Handler {
	h := &Handler{client: client, dir: directory, timeout: timeout}
	srv := mcp.NewServer(&mcp.Implementation{Name: "go-gateway", Version: "1.0.0"}, nil)
	mcp.AddTool[queryInput, any](srv, &mcp.Tool{
		Name:        "query_codebase",
		Description: "Search the configured codebase and answer a question about its implementation.",
	}, h.query)
	h.server = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{Stateless: true})
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.server.ServeHTTP(w, r)
}

func (h *Handler) query(ctx context.Context, _ *mcp.CallToolRequest, input queryInput) (*mcp.CallToolResult, any, error) {
	query := strings.Join(strings.Fields(strings.TrimSpace(input.Query)), " ")
	if query == "" {
		return toolError("query is required"), nil, nil
	}
	if len([]rune(query)) > maxQueryChars {
		return toolError(fmt.Sprintf("query must be at most %d characters", maxQueryChars)), nil, nil
	}

	callCtx := ctx
	cancel := func() {}
	if h.timeout > 0 {
		callCtx, cancel = context.WithTimeout(ctx, h.timeout)
	}
	defer cancel()

	response, err := h.client.Run(callCtx, h.dir, "Codebase query", session.CommandRequest{
		Command:   "search",
		Arguments: query,
		Agent:     "code-searcher",
		Model:     "litellm/gpt-6-luna",
		Variant:   "none",
		Parts:     []any{},
	})
	if err != nil {
		return toolError("codebase query failed; check OpenCode availability and retry"), nil, nil
	}
	clean, err := stripReasoning(response)
	if err != nil {
		return toolError("OpenCode returned an invalid query response"), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(clean)}}}, nil, nil
}

func toolError(message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: message}},
		IsError: true,
	}
}

// stripReasoning removes OpenCode reasoning parts from every parts array while
// preserving the remaining JSON response for the MCP caller.
func stripReasoning(body []byte) ([]byte, error) {
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, err
	}
	value = filterReasoning(value)
	return json.Marshal(value)
}

func filterReasoning(value any) any {
	switch item := value.(type) {
	case []any:
		filtered := make([]any, 0, len(item))
		for _, child := range item {
			if object, ok := child.(map[string]any); ok && object["type"] == "reasoning" {
				continue
			}
			filtered = append(filtered, filterReasoning(child))
		}
		return filtered
	case map[string]any:
		for key, child := range item {
			item[key] = filterReasoning(child)
		}
		return item
	default:
		return value
	}
}
