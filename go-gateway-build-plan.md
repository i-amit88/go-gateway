# Go Gateway Build Plan

The finish line is a Go gateway that authenticates callers, manages sessions, talks to OpenCode, runs background jobs, exposes a codebase-query tool over MCP, keeps a checkout fresh, and runs in Docker Compose. Use a tiny fixture repository and a fake upstream until the real OpenCode integration stage.

## Current progress

Stages 1–7 have implementation and local verification checks completed. Stages 8–9 remain. A live OpenCode/Compose smoke test is still a deployment check.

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
- [x] **Improve** · Add a fixture response that echoes the request path and query.
- [x] **Build** · Connect them through `/proxy/` using `httputil.ReverseProxy`.
- [x] **Build** · Add `/live` and `/ready`, with readiness checking the upstream.
- [x] **Improve** · Stop the upstream and follow the error from the transport to the response.
- [x] **Improve** · Validate configuration at startup.
- [x] **Improve** · Limit request body sizes and set a proxy timeout.
- [x] **Improve** · Add request logging and panic recovery.
- [x] **Improve** · Handle graceful HTTP shutdown.
- [x] **Improve** · Register the fake upstream’s `/health` on the same mux passed to `ListenAndServe`.
- [x] **Verify** · Tests confirm the fixture receives the expected path and query, readiness fails while liveness stays healthy after the upstream stops, and a slow upstream returns a bounded timeout response.
- [x] **Stage complete**
- **Go practice.** `http.Handler`, `http.ServeMux`, `httptest`, and request contexts. See `cmd/gateway/main.go` and `internal/httpapi/`.

## Stage 2 — API-key authentication

- [x] **Build** · Read an API key from configuration and protect one route with middleware.
- [x] **Build** · Accept the API key in the `X-API-Key` header.
- [x] **Improve** · Inventory the routes: `/health`, `/live`, and `/ready` are public. `/admin`, `/proxy/`, all session routes, OpenCode commands, jobs, and `/codemcp` require `X-API-Key`.
- [x] **Improve** · Apply the route policy to every existing protected route, including session create/get/delete and proxy requests.
- [x] **Improve** · Keep credentials out of logs and fail startup when a required secret is missing.
- [x] **Verify** · Router tests check absent and invalid keys on protected routes, valid authenticated requests, and public health checks.
- [x] **Stage complete**
- **Go practice.** Middleware composition, configuration validation, and table-driven tests. See `internal/httpapi/auth.go` and `router.go`.

## Stage 3 — Sessions and JSON persistence

- [x] **Build** · Implement create, get, and delete under `/sessions`.
- [x] **Build** · Store IDs, status, workdir, and timestamps in memory.
- [x] **Build** · Exercise the full lifecycle with an HTTP test.
- [x] **Improve** · Add a concurrent session-creation test.
- [x] **Verify** · `go test -race ./...` passes after adding concurrent session persistence.
- [x] **Improve** · Add a storage interface and a JSON snapshot at `SESSION_STORAGE_PATH`.
- [x] **Improve** · Load it at startup, use temp-file-plus-rename writes, and coordinate mutations so a failed save cannot leave memory reporting an uncommitted change.
- [x] **Improve** · Treat a missing file as empty and surface corrupt data at startup.
- [x] **Verify** · Tests confirm created sessions survive restart, deleted sessions stay deleted, failed writes preserve committed state, uncommitted changes are not visible, and session/job workdirs stay inside `CODE_DIRECTORY` including symlink checks.
- [x] **Stage complete**
- **Go practice.** Structs, interfaces, mutexes, JSON, and error wrapping. See `internal/session/memory.go`, `storage.go`, `file_storage.go`, and the persistence tests. Session files hold metadata.

## Stage 4 — Synchronous command execution

- [x] **Build** · Connect `POST /sessions/{id}/commands` to a fake executor.
- [x] **Build** · Then run one harmless local fixture command through `exec.CommandContext`, using an executable and argument vector in the session's workdir.
- [x] **Improve** · Exercise success, nonzero exit, launch error, timeout, and cancellation.
- [x] **Improve** · Add an executable allowlist.
- [x] **Improve** · Limit concurrent command executions.
- [x] **Improve** · Restrict operations and arguments in the gateway executor to fixture-safe `echo`, `go version`, `git status --short`, and `git rev-parse --short HEAD` commands.
- [x] **Improve** · Bound captured stdout/stderr to 64 KiB and report when output was truncated.
- [x] **Improve** · Check that the semaphore slot is released on every outcome.
- [x] **Improve** · Keep local commands and background jobs inside the configured trusted `CODE_DIRECTORY` fixture.
- [x] **Verify** · Tests confirm authenticated command output and exit code, reject invalid input before execution, cover timeout/cancellation/failure, and verify limiter capacity returns after each outcome. `go test ./...` and `go test -race ./...` pass.
- [x] **Stage complete**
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
- [x] **Improve** · Persist idempotency keys with job records and return the original job for retries without enqueueing it again.
- [x] **Improve** · Recover queued jobs on restart and mark interrupted running jobs failed.
- [x] **Improve** · Share the command executor limit with synchronous commands and drain accepted worker jobs during graceful shutdown.
- [x] **Verify** · Tests cover queued-job recovery and execution, interrupted-running-job failure and persistence, worker draining and wait deadlines. The worker and synchronous handler use the same limited executor in gateway startup. `go test ./...` and `go test -race ./internal/jobs` pass.
- [x] **Stage complete**
- **Go practice.** Goroutines, channels, worker shutdown, and state transitions.

## Stage 7 — MCP codebase query

- [x] **Build** · Serve one `query_codebase` tool at `/codemcp` over MCP Streamable HTTP.
- [x] **Build** · Use the official Go MCP client in tests to initialize, list tools, and call the tool.
- [x] **Build** · Connect the tool to the Stage 5 OpenCode create → command → dispose lifecycle with a fixture query.
- [x] **Improve** · Validate query length and input shape, return useful tool errors for upstream failures, and remove reasoning parts from responses.
- [x] **Improve** · Protect the MCP route with the API key, propagate cancellation to query execution, and retain the Stage 5 cleanup behavior.
- [x] **Verify** · Use the MCP Streamable HTTP transport and configured command deadline; the client test completes a query and cancellation tests confirm the query context reaches its runner.
- [x] **Improve** · Keep other MCP proxies out of this single-tool stage; add them only as separate follow-on passes when needed.
- [x] **Verify** · The official Go MCP client discovers the tool and gets a fixture answer; tests cover invalid input, upstream errors, reasoning removal, authentication, and OpenCode lifecycle cleanup on success.
- [x] **Stage complete**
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
