package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"example.com/go-gateway/internal/session"
)

func TestQueryCodebaseThroughMCPClient(t *testing.T) {
	directory := t.TempDir()
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/session":
			var body struct {
				Title string `json:"title"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode session request: %v", err)
			}
			if body.Title != "Codebase query" {
				t.Errorf("session title = %q, want Codebase query", body.Title)
			}
			fmt.Fprint(w, `{"id":"mcp-session"}`)
		case "/session/mcp-session/command":
			var body session.CommandRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode command request: %v", err)
			}
			if body.Command != "search" || body.Agent != "code-searcher" || body.Arguments != "Where is the gateway router configured?" {
				t.Errorf("OpenCode command request = %#v", body)
			}
			fmt.Fprint(w, `{"parts":[{"type":"reasoning","text":"private thought"},{"type":"text","text":"Router is configured in internal/httpapi/router.go."}]}`)
		case "/instance/dispose":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected upstream path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	openCode := session.NewOpenCodeClient(server.URL, server.Client())
	httpServer := httptest.NewServer(NewHandler(openCode, directory, 2*time.Second))
	defer httpServer.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, &sdk.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatalf("connect MCP client: %v", err)
	}
	defer clientSession.Close()

	listed, err := clientSession.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("list MCP tools: %v", err)
	}
	if len(listed.Tools) != 1 || listed.Tools[0].Name != "query_codebase" {
		t.Fatalf("listed tools = %#v, want query_codebase", listed.Tools)
	}

	result, err := clientSession.CallTool(ctx, &sdk.CallToolParams{
		Name:      "query_codebase",
		Arguments: map[string]any{"query": "Where is the gateway router configured?"},
	})
	if err != nil {
		t.Fatalf("call query_codebase: %v", err)
	}
	if result.IsError {
		t.Fatalf("tool returned error: %#v", result.Content)
	}
	if len(result.Content) != 1 {
		t.Fatalf("content count = %d, want 1", len(result.Content))
	}
	textResult, ok := result.Content[0].(*sdk.TextContent)
	if !ok {
		t.Fatalf("content type = %T, want TextContent", result.Content[0])
	}
	if !strings.Contains(textResult.Text, "internal/httpapi/router.go") {
		t.Errorf("tool response lacks codebase answer: %q", textResult.Text)
	}
	if strings.Contains(textResult.Text, "private thought") || strings.Contains(textResult.Text, "reasoning") {
		t.Errorf("tool response exposed reasoning: %q", textResult.Text)
	}
	wantPaths := []string{"/session", "/session/mcp-session/command", "/instance/dispose"}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Errorf("OpenCode lifecycle = %#v, want %#v", paths, wantPaths)
	}
}

func TestQueryCodebaseRejectsInvalidQuery(t *testing.T) {
	client := &neverRunClient{}
	server := httptest.NewServer(NewHandler(client, t.TempDir(), time.Second))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	clientSession, err := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil).
		Connect(ctx, &sdk.StreamableClientTransport{Endpoint: server.URL}, nil)
	if err != nil {
		t.Fatalf("connect MCP client: %v", err)
	}
	defer clientSession.Close()

	for _, query := range []string{"", strings.Repeat("x", maxQueryChars+1)} {
		result, err := clientSession.CallTool(ctx, &sdk.CallToolParams{
			Name:      "query_codebase",
			Arguments: map[string]any{"query": query},
		})
		if err != nil {
			t.Fatalf("call query_codebase: %v", err)
		}
		if !result.IsError {
			t.Fatalf("invalid query of %d characters was not reported as a tool error", len([]rune(query)))
		}
	}
	if client.called {
		t.Fatal("OpenCode runner called for invalid query")
	}
}

func TestQueryCodebasePropagatesCancellationToRunner(t *testing.T) {
	runner := &cancelAwareRunner{started: make(chan struct{}), cleaned: make(chan struct{})}
	handler := NewHandler(runner, t.TempDir(), time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	callDone := make(chan struct{})
	go func() {
		defer close(callDone)
		_, _, _ = handler.query(ctx, nil, queryInput{Query: "find the cancellation path"})
	}()
	select {
	case <-runner.started:
	case <-time.After(3 * time.Second):
		t.Fatal("OpenCode command did not start")
	}
	cancel()
	select {
	case <-runner.cleaned:
	case <-time.After(3 * time.Second):
		t.Fatal("runner cleanup did not finish after cancellation")
	}
	select {
	case <-callDone:
	case <-time.After(3 * time.Second):
		t.Fatal("MCP call did not return after cancellation")
	}
}

func TestQueryCodebaseMapsUpstreamFailureToToolError(t *testing.T) {
	handler := NewHandler(failingRunner{}, t.TempDir(), time.Second)
	result, _, err := handler.query(context.Background(), nil, queryInput{Query: "find the router"})
	if err != nil {
		t.Fatalf("query returned protocol error: %v", err)
	}
	if !result.IsError {
		t.Fatal("upstream failure was not marked as a tool error")
	}
	got := result.Content[0].(*sdk.TextContent).Text
	if !strings.Contains(got, "check OpenCode availability") {
		t.Errorf("tool error = %q, want actionable guidance", got)
	}
	if strings.Contains(got, "upstream-secret") {
		t.Errorf("tool error leaked internal upstream detail: %q", got)
	}
}

type cancelAwareRunner struct {
	started chan struct{}
	cleaned chan struct{}
}

type failingRunner struct{}

func (failingRunner) Run(context.Context, string, string, session.CommandRequest) ([]byte, error) {
	return nil, errors.New("upstream-secret")
}

func (r *cancelAwareRunner) Run(ctx context.Context, _ string, _ string, _ session.CommandRequest) ([]byte, error) {
	close(r.started)
	<-ctx.Done()
	// The Stage 5 runner owns cleanup after cancellation; this hook models its
	// completion so this test can focus on context propagation through the MCP tool.
	close(r.cleaned)
	return nil, ctx.Err()
}

type neverRunClient struct {
	called bool
}

func (c *neverRunClient) Run(context.Context, string, string, session.CommandRequest) ([]byte, error) {
	c.called = true
	return nil, nil
}
