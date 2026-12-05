# Go Gateway Build Plan

The finish line is a Go gateway that authenticates callers, manages sessions, talks to OpenCode, runs background jobs, exposes a codebase-query tool over MCP, keeps a checkout fresh, and runs in Docker Compose. Use a tiny fixture repository and a fake upstream until the real OpenCode integration stage.

## Current progress

HTTP routing, API-key middleware, session persistence, and synchronous command execution are in place. Close the remaining checks in Stages 1–4 before starting the OpenCode integration.

## How to track progress

Change `[ ]` to `[x]` as soon as you finish an item. Work through each stage from top to bottom. Tick **Stage complete** after its implementation and verification items are checked. Apply the Stage 2 route policy whenever you add a new endpoint.

## The learning loop

1. **Build.** Write the smallest usable version and demonstrate it through HTTP or the package's public methods.
2. **Review.** Explain the request flow aloud, name who owns each piece of state, and trigger one failure.
3. **Improve.** Make one focused change based on what failed or was hard to explain. Add a regression check for that behavior and repeat the demo.
4. **Finish.** Run the exit check. Commit the first pass and the improvement separately so you can revisit your decisions.

From the module root, use `go test ./...` at each checkpoint and `go test -race ./...` after adding shared mutable state or goroutines. Check `go version` against the module's Go directive before starting. Use the toolchain version declared in `go.mod`.

## Stage 1 — HTTP gateway and fake upstream

- [x] **Build** · Start `cmd/gateway` with `net/http` and a tiny `cmd/upstream` with an echo handler.
- [ ] **Improve** · Add a fixture response that echoes the request path and query.
- [x] **Build** · Connect them through `/proxy/` using `httputil.ReverseProxy`.
- [x] **Build** · Add `/live` and `/ready`, with readiness checking the upstream.
- [x] **Improve** · Stop the upstream and follow the error from the transport to the response.
- [x] **Improve** · Validate configuration at startup.
- [x] **Improve** · Limit request body sizes and set a proxy timeout.
- [x] **Improve** · Add request logging and panic recovery.
- [x] **Improve** · Handle graceful HTTP shutdown.
- [ ] **Improve** · Register the fake upstream’s `/health` on the same mux passed to `ListenAndServe`. The gateway probes that route, but the fake currently registers it on the default mux.
- [ ] **Verify** · The fake receives the expected path and query, a stopped upstream makes readiness fail while liveness stays healthy, and a slow upstream gets a bounded response.
- [ ] **Stage complete**
- **Go practice.** `http.Handler`, `http.ServeMux`, `httptest`, and request contexts. See `cmd/gateway/main.go` and `internal/httpapi/`.

## Stage 2 — API-key authentication

- [x] **Build** · Read an API key from configuration and protect one route with middleware.
- [x] **Build** · Accept the API key in the `X-API-Key` header.
- [ ] **Improve** · Inventory the routes and decide which are public.
- [ ] **Improve** · Apply the route policy to the routes that exist. In the gateway router, `/admin` and session commands already use the API-key middleware.
- [x] **Improve** · Keep credentials out of logs and fail startup when a required secret is missing.
- [ ] **Verify** · Absent and invalid credentials cannot reach protected handlers, valid credentials can, and deliberately public health checks remain accessible.
- [ ] **Stage complete**
- **Go practice.** Middleware composition, configuration validation, and table-driven tests. See `internal/httpapi/auth.go` and `router.go`.

## Stage 3 — Sessions and JSON persistence

- [x] **Build** · Implement create, get, and delete under `/sessions`.
- [x] **Build** · Store IDs, status, workdir, and timestamps in memory.
- [x] **Build** · Exercise the full lifecycle with an HTTP test.
- [x] **Improve** · Add a concurrent session-creation test.
- [ ] **Verify** · Run the race detector.
- [x] **Improve** · Add a storage interface and a JSON snapshot at `SESSION_STORAGE_PATH`.
- [x] **Improve** · Load it at startup, use temp-file-plus-rename writes, and coordinate mutations so a failed save cannot leave memory reporting an uncommitted change.
- [x] **Improve** · Treat a missing file as empty and surface corrupt data at startup.
- [ ] **Verify** · A created session survives restart, a deleted session stays deleted, and a simulated write error leaves the previous state usable. Verify that workdirs are confined to the fixture workspace.
- [ ] **Stage complete**
- **Go practice.** Structs, interfaces, mutexes, JSON, and error wrapping. See `internal/session/memory.go`, `storage.go`, `file_storage.go`, and the persistence tests. Session files hold metadata.

## Stage 4 — Synchronous command execution

- [x] **Build** · Connect `POST /sessions/{id}/commands` to a fake executor.
- [x] **Build** · Then run one harmless local fixture command through `exec.CommandContext`, using an executable and argument vector in the session's workdir.
- [ ] **Improve** · Exercise success, nonzero exit, launch error, timeout, and cancellation.
- [x] **Improve** · Add an executable allowlist.
- [x] **Improve** · Limit concurrent command executions.
- [ ] **Improve** · Restrict allowed operations and arguments.
- [ ] **Improve** · Bound command output.
- [x] **Improve** · Check that the semaphore slot is released on every outcome.
- [ ] **Improve** · Keep this local exercise on a trusted fixture.
- [ ] **Verify** · An authenticated request returns the expected output and exit code, invalid input is rejected before execution, and a canceled or failed command leaves capacity for the next request.
- [ ] **Stage complete**
- **Go practice.** Context propagation, subprocess errors, and semaphore ownership. See `internal/session/command_executor.go`, `limiter.go`, and `session_handlers.go`.

## Stage 5 — OpenCode session and command lifecycle

- [x] **Build** · With an `httptest` upstream, create an OpenCode session, send one known command, and dispose of the instance.
- [x] **Build** · Expose the lifecycle through `POST /command`.
- [x] **Build** · Add `/session/command` as an alias for `/command`.
- [x] **Improve** · Force a command failure after session creation and verify the client still attempts disposal.
- [x] **Improve** · Ensure cleanup still gets a bounded attempt after cancellation.
- [x] **Improve** · Use the request's `directory` as the workspace, serialize gateway operations through OpenCode's client, and validate that the directory exists.
- [x] **Improve** · Keep local subprocess execution and OpenCode HTTP calls as distinct implementations.
- [x] **Verify** · Fake-server tests cover create → command → dispose, cleanup after command failure, both protected HTTP aliases, malformed requests, and response forwarding. `go test ./...` passes. A live OpenCode deployment smoke test remains for deployment verification.
- [x] **Stage complete**
- **Go practice.** Typed HTTP clients, response body ownership, and cleanup with `defer`.

## Stage 6 — Background jobs and durable recovery

- [x] **Build** · Add `POST /jobs` returning `202` and a job ID, and `GET /jobs/{id}` for polling.
- [x] **Build** · Start with one worker and a bounded in-memory queue using the local command executor.
- [x] **Build** · Track queued, running, succeeded, and failed.
- [x] **Improve** · Fill the queue and return `429` with `Retry-After`.
- [x] **Improve** · Add durable job records in a JSON snapshot configured by `JOB_STORAGE_PATH`.
- [ ] **Improve** · Coordinate submission and persistence so duplicate requests cannot enqueue duplicate work.
- [ ] **Improve** · Recover queued jobs on restart and mark interrupted running jobs failed.
- [ ] **Improve** · Share execution capacity with synchronous queries and drain workers on shutdown.
- [x] **Verify** · Manager and storage tests cover job persistence across manager reconstruction, missing files, corrupt JSON, and persisted updates. Configuration tests cover the default and custom job storage path. `go test ./...` passes. Idempotency and restart re-enqueue/recovery remain for later steps. Add callbacks, artifacts, and retention as separate passes as integrations need them.
- [ ] **Stage complete**
- **Go practice.** Goroutines, channels, worker shutdown, and state transitions.

## Stage 7 — MCP codebase query

- [ ] **Build** · Serve one `query_codebase` tool at `/codemcp` backed by a fake result.
- [ ] **Build** · Use an MCP client to initialize, list tools, and call the tool.
- [ ] **Build** · Connect it to the Stage 5 lifecycle with a small fixture query.
- [ ] **Improve** · Validate query length and input shape, map upstream failures to useful tool errors, and keep internal reasoning out of tool responses.
- [ ] **Improve** · Exercise authentication, cancellation, and cleanup through the MCP transport.
- [ ] **Verify** · Check that HTTP deadlines let MCP responses stream and that cancellation still stops upstream work.
- [ ] **Improve** · Add other MCP proxies only as individual follow-on passes when needed.
- [ ] **Verify** · A real MCP client discovers the tool and answers a question about the fixture repo, and malformed input or upstream failure yields a usable error without leaving active work behind.
- [ ] **Stage complete**
- **Go practice.** Transport and tool boundaries, JSON schemas, and integration testing.

## Stage 8 — Repository sync and maintenance

- [ ] **Build** · Write an on-demand sync for one approved repository.
- [ ] **Build** · Test with a temporary local Git remote and fixture checkout.
- [ ] **Build** · Record the resulting commit and when the sync finished.
- [ ] **Improve** · Add scheduled execution, exclude overlapping syncs, and coordinate workspace maintenance with active commands and jobs.
- [ ] **Improve** · Preserve a usable checkout if a fetch fails.
- [ ] **Improve** · Add index refresh or prewarming as a separate pass if the selected search backend needs it.
- [ ] **Verify** · A new fixture commit becomes visible in the next codebase query, a sync cannot change the workspace under an active command, and a failed fetch leaves the last usable revision available.
- [ ] **Stage complete**
- **Go practice.** Timers, cancellation, workspace coordination, and tests with temporary directories.

## Stage 9 — Docker Compose and end-to-end verification

- [ ] **Build** · Package the gateway with a multi-stage Docker build.
- [ ] **Build** · Run it alongside OpenCode in Compose, with an explicit config, a mounted fixture checkout, and a persistent data volume.
- [ ] **Improve** · Keep OpenCode on the internal network, configure the gateway's secrets at runtime, and verify container permissions and graceful shutdown.
- [ ] **Improve** · Add safe operational logs for request IDs, job state changes, and sync outcomes.
- [ ] **Improve** · Restart the services and inspect what actually survives.
- [ ] **Verify** · A clean Compose start reaches readiness, an authenticated client can query the fixture through MCP and complete a background job, sync makes a new revision queryable, and a restart preserves session metadata and job records. Record the exact smoke-test commands in the project README.
- [ ] **Stage complete**
- **Go practice.** Process signals, server lifecycle, and configuration at deployment boundaries.
