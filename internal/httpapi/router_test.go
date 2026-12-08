package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/go-gateway/internal/jobs"
	"example.com/go-gateway/internal/session"
)

type fakeOpenCodeRunner struct {
	workingDir string
	title      string
	command    session.CommandRequest
	calls      int
}

func (f *fakeOpenCodeRunner) Run(_ context.Context, workingDir string, title string, command session.CommandRequest) ([]byte, error) {
	f.workingDir = workingDir
	f.title = title
	f.command = command
	f.calls++
	return []byte(`{"result":"ok"}`), nil
}

func testReadyCheck(ctx context.Context) error {
	return nil
}

func testCommandExecutor() session.CommandExecutor {
	return session.NewOSCommandExecutor([]string{"echo"})
}

func newSessionTestRouter(t *testing.T) http.Handler {
	t.Helper()
	manager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	worker := jobs.NewWorker(manager, testCommandExecutor(), 4)
	return NewRouter(
		http.NotFoundHandler(),
		time.Second,
		"test-key",
		testReadyCheck,
		session.NewMemorySessionManager(),
		testCommandExecutor(),
		time.Second,
		session.NewOpenCodeClient("http://localhost", http.DefaultClient),
		manager,
		worker,
	)
}

func TestHealthHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	res := httptest.NewRecorder()

	healthHandler(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", res.Code)
	}

	if res.Body.String() != "OK\n" {
		t.Fatalf("expected body %q, got %q", "OK\n", res.Body.String())
	}
}

func TestLiveHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/live", nil)
	res := httptest.NewRecorder()

	liveHandler(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", res.Code)
	}

	if res.Body.String() != "OK\n" {
		t.Fatalf("expected body %q, got %q", "OK\n", res.Body.String())
	}
}

func TestLiveRouteIsPublic(t *testing.T) {
	manager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(http.NotFoundHandler(), time.Second, "test-key", testReadyCheck, session.NewMemorySessionManager(), testCommandExecutor(), time.Second, session.NewOpenCodeClient("http://localhost", http.DefaultClient), manager, jobs.NewWorker(manager, testCommandExecutor(), 4))
	req := httptest.NewRequest(http.MethodGet, "/live", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", res.Code)
	}

	if res.Body.String() != "OK\n" {
		t.Fatalf("expected body %q, got %q", "OK\n", res.Body.String())
	}
}

func TestCodebaseMCPRouteRequiresAPIKey(t *testing.T) {
	manager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	codeDirectory := t.TempDir()
	router := NewRouter(
		http.NotFoundHandler(),
		time.Second,
		"test-key",
		testReadyCheck,
		session.NewMemorySessionManager(),
		testCommandExecutor(),
		time.Second,
		&fakeOpenCodeRunner{},
		manager,
		jobs.NewWorker(manager, testCommandExecutor(), 4),
		codeDirectory,
	)
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`

	unauthorized := httptest.NewRequest(http.MethodPost, "/codemcp", strings.NewReader(body))
	unauthorized.Header.Set("Content-Type", "application/json")
	unauthorizedResponse := httptest.NewRecorder()
	router.ServeHTTP(unauthorizedResponse, unauthorized)
	if unauthorizedResponse.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated MCP status = %d, want %d", unauthorizedResponse.Code, http.StatusUnauthorized)
	}

	authorized := httptest.NewRequest(http.MethodPost, "/codemcp", strings.NewReader(body))
	authorized.Header.Set("Content-Type", "application/json")
	authorized.Header.Set(APIKeyHeader, "test-key")
	authorized.Header.Set("Accept", "application/json, text/event-stream")
	authorizedResponse := httptest.NewRecorder()
	router.ServeHTTP(authorizedResponse, authorized)
	if authorizedResponse.Code != http.StatusOK {
		t.Fatalf("authenticated MCP initialize status = %d, want %d; body=%s", authorizedResponse.Code, http.StatusOK, authorizedResponse.Body.String())
	}
}

func TestRouterProxiesWithoutProxyPrefix(t *testing.T) {
	var receivedPath string

	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		_, _ = w.Write([]byte("response from upstream"))
	})

	manager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(upstream, 2*time.Second, "test-key", testReadyCheck, session.NewMemorySessionManager(), testCommandExecutor(), time.Second, session.NewOpenCodeClient("http://localhost", http.DefaultClient), manager, jobs.NewWorker(manager, testCommandExecutor(), 4))
	req := httptest.NewRequest(http.MethodGet, "/proxy/hello", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if receivedPath != "/hello" {
		t.Fatalf("expected upstream path /hello, got %q", receivedPath)
	}

	if res.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", res.Code)
	}

	if res.Body.String() != "response from upstream" {
		t.Fatalf("unexpected response body %q", res.Body.String())
	}
}

func TestAdminRouteRejectsMissingAPIKey(t *testing.T) {
	manager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(http.NotFoundHandler(), time.Second, "test-key", testReadyCheck, session.NewMemorySessionManager(), testCommandExecutor(), time.Second, session.NewOpenCodeClient("http://localhost", http.DefaultClient), manager, jobs.NewWorker(manager, testCommandExecutor(), 4))
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", res.Code)
	}
}

func TestAdminRouteRejectsInvalidAPIKey(t *testing.T) {
	manager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(http.NotFoundHandler(), time.Second, "test-key", testReadyCheck, session.NewMemorySessionManager(), testCommandExecutor(), time.Second, session.NewOpenCodeClient("http://localhost", http.DefaultClient), manager, jobs.NewWorker(manager, testCommandExecutor(), 4))
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set(APIKeyHeader, "wrong-key")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", res.Code)
	}
}

func TestAdminRouteAcceptsValidAPIKey(t *testing.T) {
	manager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(http.NotFoundHandler(), time.Second, "test-key", testReadyCheck, session.NewMemorySessionManager(), testCommandExecutor(), time.Second, session.NewOpenCodeClient("http://localhost", http.DefaultClient), manager, jobs.NewWorker(manager, testCommandExecutor(), 4))
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set(APIKeyHeader, "test-key")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", res.Code)
	}

	if res.Body.String() != "admin area\n" {
		t.Fatalf("unexpected response body %q", res.Body.String())
	}
}

func TestHealthRouteRemainsPublic(t *testing.T) {
	manager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(http.NotFoundHandler(), time.Second, "test-key", testReadyCheck, session.NewMemorySessionManager(), testCommandExecutor(), time.Second, session.NewOpenCodeClient("http://localhost", http.DefaultClient), manager, jobs.NewWorker(manager, testCommandExecutor(), 4))
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", res.Code)
	}
}

func TestRouterReturnsBadGatewayWhenUpstreamUnavailable(t *testing.T) {
	target, err := url.Parse("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
	}

	manager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(proxy, 2*time.Second, "test-key", testReadyCheck, session.NewMemorySessionManager(), testCommandExecutor(), time.Second, session.NewOpenCodeClient("http://localhost", http.DefaultClient), manager, jobs.NewWorker(manager, testCommandExecutor(), 4))
	req := httptest.NewRequest(http.MethodGet, "/proxy/hello", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadGateway {
		t.Fatalf("expected status 502, got %d", res.Code)
	}

	if res.Body.String() != "upstream unavailable\n" {
		t.Fatalf("unexpected response body %q", res.Body.String())
	}
}

func TestWithTimeoutCancelsNextHandler(t *testing.T) {
	reachedNext := make(chan struct{})
	observedCancellation := make(chan struct{})

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(reachedNext)
		<-r.Context().Done()
		close(observedCancellation)
	})

	handler := withTimeout(20*time.Millisecond, next)
	req := httptest.NewRequest(http.MethodGet, "/slow", nil)
	res := httptest.NewRecorder()
	done := make(chan struct{})

	go func() {
		handler.ServeHTTP(res, req)
		close(done)
	}()

	select {
	case <-reachedNext:
	case <-time.After(time.Second):
		t.Fatal("next handler was not called")
	}

	select {
	case <-observedCancellation:
	case <-time.After(time.Second):
		t.Fatal("next handler did not observe context cancellation")
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timeout handler did not finish")
	}
}

func TestCreateSessionRoute(t *testing.T) {
	router := newSessionTestRouter(t)
	workingDir := t.TempDir()
	req := httptest.NewRequest(
		http.MethodPost,
		"/sessions",
		strings.NewReader(`{"working_dir":"`+workingDir+`"}`),
	)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d", res.Code)
	}

	var created session.Session
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if created.ID == "" {
		t.Fatal("expected created session ID")
	}
	if created.WorkingDir != workingDir {
		t.Fatalf("expected working directory %q, got %q", workingDir, created.WorkingDir)
	}
}

func TestCreateSessionRouteRejectsInvalidJSON(t *testing.T) {
	router := newSessionTestRouter(t)
	req := httptest.NewRequest(
		http.MethodPost,
		"/sessions",
		strings.NewReader(`{"working_dir":`),
	)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", res.Code)
	}
}

func TestCreateSessionRouteRequiresWorkingDirectory(t *testing.T) {
	router := newSessionTestRouter(t)
	req := httptest.NewRequest(
		http.MethodPost,
		"/sessions",
		strings.NewReader(`{}`),
	)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", res.Code)
	}
}

func TestGetAndDeleteSessionRoutes(t *testing.T) {
	manager := session.NewMemorySessionManager()
	jobManager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(
		http.NotFoundHandler(),
		time.Second,
		"test-key",
		testReadyCheck,
		manager,
		testCommandExecutor(),
		time.Second,
		session.NewOpenCodeClient("http://localhost", http.DefaultClient),
		jobManager,
		jobs.NewWorker(jobManager, testCommandExecutor(), 4),
	)

	created, err := manager.Create(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	getRequest := httptest.NewRequest(
		http.MethodGet,
		"/sessions/"+created.ID,
		nil,
	)
	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, getRequest)

	if getResponse.Code != http.StatusOK {
		t.Fatalf("expected GET status 200, got %d", getResponse.Code)
	}

	deleteRequest := httptest.NewRequest(
		http.MethodDelete,
		"/sessions/"+created.ID,
		nil,
	)
	deleteResponse := httptest.NewRecorder()
	router.ServeHTTP(deleteResponse, deleteRequest)

	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("expected DELETE status 204, got %d", deleteResponse.Code)
	}

	getAfterDelete := httptest.NewRecorder()
	router.ServeHTTP(getAfterDelete, getRequest)
	if getAfterDelete.Code != http.StatusNotFound {
		t.Fatalf("expected GET after delete status 404, got %d", getAfterDelete.Code)
	}
}

func TestSessionRoutesReturnNotFoundForUnknownID(t *testing.T) {
	router := newSessionTestRouter(t)

	getRequest := httptest.NewRequest(http.MethodGet, "/sessions/missing", nil)
	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, getRequest)

	if getResponse.Code != http.StatusNotFound {
		t.Fatalf("expected GET status 404, got %d", getResponse.Code)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/sessions/missing", nil)
	deleteResponse := httptest.NewRecorder()
	router.ServeHTTP(deleteResponse, deleteRequest)

	if deleteResponse.Code != http.StatusNotFound {
		t.Fatalf("expected DELETE status 404, got %d", deleteResponse.Code)
	}
}

func TestCommandRouteRequiresAPIKey(t *testing.T) {
	manager := session.NewMemorySessionManager()
	jobManager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	created, err := manager.Create(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	router := NewRouter(
		http.NotFoundHandler(),
		time.Second,
		"test-key",
		testReadyCheck,
		manager,
		testCommandExecutor(),
		time.Second,
		session.NewOpenCodeClient("http://localhost", http.DefaultClient),
		jobManager,
		jobs.NewWorker(jobManager, testCommandExecutor(), 4),
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/sessions/"+created.ID+"/commands",
		strings.NewReader(`{"command":"echo","args":["hello"]}`),
	)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", res.Code)
	}
}

func TestOpenCodeCommandRoutesRequireAPIKey(t *testing.T) {
	for _, path := range []string{"/command", "/session/command"} {
		router := newSessionTestRouter(t)
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"directory":"/tmp","command":"search"}`))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusUnauthorized {
			t.Errorf("%s status = %d, want 401", path, res.Code)
		}
	}
}

func TestOpenCodeCommandRouteForwardsCommandAndReturnsResult(t *testing.T) {
	workspace := t.TempDir()
	runner := &fakeOpenCodeRunner{}
	jobManager, err := jobs.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(
		http.NotFoundHandler(), time.Second, "test-key", testReadyCheck,
		session.NewMemorySessionManager(), testCommandExecutor(), time.Second, runner,
		jobManager, jobs.NewWorker(jobManager, testCommandExecutor(), 4),
	)
	for _, path := range []string{"/command", "/session/command"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(
			fmt.Sprintf(`{"directory":%q,"title":"test title","sessionID":"ignored","command":"search","arguments":"find gateway"}`, workspace),
		))
		req.Header.Set("X-API-Key", "test-key")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusOK || res.Body.String() != `{"result":"ok"}` {
			t.Fatalf("%s response = %d %q", path, res.Code, res.Body.String())
		}
	}
	if runner.calls != 2 {
		t.Fatalf("runner called %d times, want once for each alias", runner.calls)
	}
	if runner.workingDir != workspace || runner.title != "test title" {
		t.Errorf("runner got directory=%q title=%q", runner.workingDir, runner.title)
	}
	if runner.command.Command != "search" || runner.command.Args != nil {
		t.Errorf("command = %#v, want search command", runner.command)
	}
}

func TestOpenCodeCommandRouteRejectsMissingDirectoryAndCommand(t *testing.T) {
	router := newSessionTestRouter(t)
	tests := []struct {
		name string
		body string
	}{
		{name: "missing directory", body: `{"command":"search"}`},
		{name: "missing command", body: `{"directory":"/tmp"}`},
		{name: "invalid JSON", body: `{`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/command", strings.NewReader(test.body))
			req.Header.Set("X-API-Key", "test-key")
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", res.Code)
			}
		})
	}
}
