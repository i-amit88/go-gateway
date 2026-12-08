package session

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeCommandExecutor struct {
	result     CommandResult
	err        error
	calls      int
	workingDir string
	command    string
	args       []string
}

func (f *fakeCommandExecutor) Execute(
	ctx context.Context,
	workingDir string,
	command string,
	args []string,
) (CommandResult, error) {
	f.calls++
	f.workingDir = workingDir
	f.command = command
	f.args = args
	return f.result, f.err
}

func TestSessionHandlerCommandReturnsResult(t *testing.T) {
	manager := NewMemorySessionManager()
	workingDir := t.TempDir()
	created, err := manager.Create(context.Background(), workingDir)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	executor := &fakeCommandExecutor{
		result: CommandResult{Output: "hello\n", ExitCode: 0},
	}
	handler := NewSessionHandler(manager, executor, time.Second)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sessions/{id}/commands", handler.Command)

	req := httptest.NewRequest(
		http.MethodPost,
		"/sessions/"+created.ID+"/commands",
		strings.NewReader(`{"command":"echo","args":["hello"]}`),
	)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", res.Code)
	}

	var result CommandResult
	if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.Output != "hello\n" || result.ExitCode != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if executor.workingDir != workingDir {
		t.Fatalf("expected working directory %q, got %q", workingDir, executor.workingDir)
	}
	if executor.command != "echo" {
		t.Fatalf("expected command echo, got %q", executor.command)
	}
}

func TestSessionHandlerCommandReturnsNotFoundForMissingSession(t *testing.T) {
	handler := NewSessionHandler(
		NewMemorySessionManager(),
		&fakeCommandExecutor{},
		time.Second,
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sessions/{id}/commands", handler.Command)

	req := httptest.NewRequest(
		http.MethodPost,
		"/sessions/missing/commands",
		strings.NewReader(`{"command":"echo"}`),
	)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", res.Code)
	}
}

func TestSessionHandlerCommandRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "invalid JSON", body: `{"command":`},
		{name: "missing command", body: `{"args":["hello"]}`},
		{name: "unknown field", body: `{"command":"echo","shell":true}`},
		{name: "multiple JSON values", body: `{"command":"echo"}{"command":"go"}`},
		{name: "OpenCode-only fields", body: `{"command":"echo","agent":"code-searcher"}`},
		{name: "too many arguments", body: `{"command":"echo","args":["1","2","3","4","5","6","7","8","9","10","11","12","13","14","15","16","17","18","19","20","21","22","23","24","25","26","27","28","29","30","31","32","33"]}`},
		{name: "argument too long", body: `{"command":"echo","args":["` + strings.Repeat("x", maxCommandArgBytes+1) + `"]}`},
	}
	manager := NewMemorySessionManager()
	created, err := manager.Create(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	executor := &fakeCommandExecutor{}
	handler := NewSessionHandler(manager, executor, time.Second)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sessions/{id}/commands", handler.Command)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/sessions/"+created.ID+"/commands", strings.NewReader(tt.body))
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, req)

			if res.Code != http.StatusBadRequest {
				t.Fatalf("expected status 400, got %d", res.Code)
			}
		})
	}
	if executor.calls != 0 {
		t.Fatalf("executor called %d times for invalid requests, want 0", executor.calls)
	}
}

func TestSessionHandlerCommandReturnsForbiddenForDisallowedCommand(t *testing.T) {
	manager := NewMemorySessionManager()
	created, err := manager.Create(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	handler := NewSessionHandler(
		manager,
		&fakeCommandExecutor{err: ErrCommandNotAllowed},
		time.Second,
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sessions/{id}/commands", handler.Command)

	req := httptest.NewRequest(
		http.MethodPost,
		"/sessions/"+created.ID+"/commands",
		strings.NewReader(`{"command":"rm"}`),
	)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusForbidden {
		t.Fatalf("expected status 403, got %d", res.Code)
	}
}

func TestSessionHandlerCommandReturnsGatewayTimeout(t *testing.T) {
	manager := NewMemorySessionManager()
	created, err := manager.Create(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	handler := NewSessionHandler(
		manager,
		&fakeCommandExecutor{err: context.DeadlineExceeded},
		time.Second,
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sessions/{id}/commands", handler.Command)

	req := httptest.NewRequest(
		http.MethodPost,
		"/sessions/"+created.ID+"/commands",
		strings.NewReader(`{"command":"sleep","args":["1"]}`),
	)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected status 504, got %d", res.Code)
	}
}

func TestSessionHandlerCommandReturnsTooManyRequests(t *testing.T) {
	manager := NewMemorySessionManager()
	created, err := manager.Create(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	handler := NewSessionHandler(
		manager,
		&fakeCommandExecutor{err: ErrConcurrencyLimit},
		time.Second,
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sessions/{id}/commands", handler.Command)

	req := httptest.NewRequest(
		http.MethodPost,
		"/sessions/"+created.ID+"/commands",
		strings.NewReader(`{"command":"echo"}`),
	)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", res.Code)
	}
}

var _ CommandExecutor = (*fakeCommandExecutor)(nil)
