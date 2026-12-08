package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"example.com/go-gateway/internal/jobs"
	"example.com/go-gateway/internal/mcp"
	"example.com/go-gateway/internal/session"
)

func healthHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "OK")
}

func adminHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "admin area")
}

func liveHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "OK")
}

func NewRouter(
	proxy http.Handler,
	proxyTimeout time.Duration,
	apiKey string,
	readyCheck func(context.Context) error,
	sessionManager session.SessionManager,
	executor session.CommandExecutor,
	commandTimeout time.Duration,
	opencodeClient session.OpenCodeRunner,
	jobManager *jobs.Manager,
	jobWorker *jobs.Worker,
	codeDirectory ...string,
) http.Handler {
	mux := http.NewServeMux()
	protectedAdmin := WithAPIKey(
		apiKey,
		http.HandlerFunc(adminHandler),
	)
	mux.HandleFunc("/health", healthHandler)
	proxyHandler := http.StripPrefix("/proxy", proxy)
	sessions := session.NewSessionHandler(
		sessionManager,
		executor,
		commandTimeout,
	)
	opencodeHandler := session.NewOpenCodeHandler(opencodeClient, commandTimeout)
	jobHandler := jobs.NewHandler(jobManager, jobWorker, codeDirectory...)
	timeoutProxy := withTimeout(
		proxyTimeout,
		proxyHandler,
	)
	mux.Handle("/proxy/", WithAPIKey(apiKey, timeoutProxy))
	mux.Handle("/admin", protectedAdmin)
	mux.HandleFunc("/live", liveHandler)
	mux.Handle(
		"/ready",
		readyHandler(readyCheck),
	)
	mux.Handle("POST /sessions", WithAPIKey(apiKey, http.HandlerFunc(sessions.Create)))
	mux.Handle("GET /sessions/{id}", WithAPIKey(apiKey, http.HandlerFunc(sessions.Get)))
	mux.Handle("DELETE /sessions/{id}", WithAPIKey(apiKey, http.HandlerFunc(sessions.Delete)))
	mux.Handle(
		"POST /sessions/{id}/commands",
		WithAPIKey(apiKey, http.HandlerFunc(sessions.Command)),
	)
	mux.Handle("POST /command", WithAPIKey(apiKey, http.HandlerFunc(opencodeHandler.Command)))
	mux.Handle("POST /session/command", WithAPIKey(apiKey, http.HandlerFunc(opencodeHandler.Command)))
	mux.Handle(
		"POST /jobs",
		WithAPIKey(apiKey, http.HandlerFunc(jobHandler.Submit)),
	)
	mux.Handle(
		"GET /jobs/{id}",
		WithAPIKey(apiKey, http.HandlerFunc(jobHandler.Get)),
	)
	if len(codeDirectory) > 0 {
		codebase := mcp.NewHandler(opencodeClient, codeDirectory[0], commandTimeout)
		mux.Handle("/codemcp", WithAPIKey(apiKey, codebase))
	}

	return mux
}
