# Go Gateway

Go Gateway is a small Go HTTP service that sits between clients and code tools. It authenticates API requests, proxies HTTP traffic, stores local session and job metadata, runs a limited set of commands in a configured workspace, and exposes an MCP tool for codebase questions.

The gateway is the backend service in this project. OpenCode is a separate upstream service: the gateway asks it to create a session, run a command with the configured code-search agent, and dispose of the session. This repository does not build or run the OpenCode service itself.

## Architecture

```mermaid
flowchart LR
    Client[API client]
    MCPClient[MCP client]
    Gateway[Go Gateway :8080\nAPI key, routing, limits]
    Upstream[HTTP upstream / demo server :9090]
    OpenCode[OpenCode server :4096\nagent and model]
    Workspace[(CODE_DIRECTORY\ntrusted checkout)]
    SessionStore[(data/sessions.json)]
    JobStore[(data/jobs.json)]
    Worker[Background job worker]

    Client -->|X-API-Key| Gateway
    MCPClient -->|Streamable HTTP + X-API-Key\n/codemcp: query_codebase| Gateway
    Gateway -->|/proxy/*| Upstream
    Gateway -->|/ready checks /health| Upstream
    Gateway -->|/command and MCP query\ncreate session → command → dispose| OpenCode
    Gateway -->|/sessions/* commands| Workspace
    Gateway -->|submit and poll jobs| Worker
    Worker --> Workspace
    Gateway --> SessionStore
    Gateway --> JobStore
    OpenCode --> Workspace
```

The gateway exposes three public health routes: `GET /health`, `GET /live`, and `GET /ready`. All other routes require the `X-API-Key` header. `/ready` checks the HTTP upstream's `/health` route; it does not check OpenCode.

## Prerequisites

- Go 1.27.3 or newer, matching the Go version in `go.mod`.
- Git, if your `CODE_DIRECTORY` is a Git checkout or you want to use the allowed Git inspection commands.
- An absolute path to an existing trusted directory for `CODE_DIRECTORY`.
- An OpenCode server compatible with the session and command endpoints for `/command` and `/codemcp`. This is optional if you only want to try the gateway health routes and HTTP proxy.
- `curl` for the HTTP examples below. `jq` is optional and used to extract IDs in examples.

The repository includes a small fake HTTP upstream at `cmd/upstream`. It supports `/health`, `/hello`, `/echo`, and `/slow`. It is useful for proxy and readiness checks, but it does not implement OpenCode's session API. Set `OPENCODE_URL` to a real compatible OpenCode server to use codebase queries.

## Configure and run locally

Create a fixture directory and initialize it as a Git repository if desired:

```sh
mkdir -p ./fixtures/codebase
git -C ./fixtures/codebase init
```

Create a root `.env` file. `.env` is ignored by Git, so keep secrets there rather than committing them:

```sh
cat > .env <<EOF
PORT=8080
UPSTREAM_URL=http://localhost:9090
OPENCODE_URL=http://localhost:4096
CODE_DIRECTORY=$PWD/fixtures/codebase
API_KEY=$(openssl rand -hex 32)
PROXY_TIMEOUT=2s
COMMAND_TIMEOUT=2m
COMMAND_CONCURRENCY=2
SESSION_STORAGE_PATH=data/sessions.json
JOB_STORAGE_PATH=data/jobs.json
EOF
```

`OPENCODE_URL` above is an example. Start a compatible OpenCode server at that address before using `/command` or `/codemcp`. If it runs elsewhere, change the value. When `OPENCODE_URL` is omitted, it defaults to `UPSTREAM_URL`.

Run the fake upstream and gateway in separate terminals from the repository root:

```sh
go run ./cmd/upstream
```

```sh
go run ./cmd/gateway
```

Alternatively, `make run-both` builds and starts the gateway and fake upstream together. It still requires a valid `API_KEY` and `CODE_DIRECTORY` configuration, and OpenCode-dependent routes still require a compatible OpenCode server.

## Try the gateway

Load `.env` into the current shell so the examples can use the configured key and workspace:

```sh
set -a
. ./.env
set +a
```

Check liveness and readiness:

```sh
curl -i http://localhost:8080/live
curl -i http://localhost:8080/ready
```

Proxy a request through the fake upstream. The response includes the path and query received by the upstream:

```sh
curl -sS -H "X-API-Key: $API_KEY" \
  'http://localhost:8080/proxy/echo?topic=gateway&tag=go&tag=mcp'
```

### Create a session and run a local command

Sessions persist metadata (ID, status, working directory, and timestamps). Their working directory must be inside `CODE_DIRECTORY`.

```sh
curl -sS -X POST http://localhost:8080/sessions \
  -H "X-API-Key: $API_KEY" \
  -H 'Content-Type: application/json' \
  -d "{\"working_dir\":\"$CODE_DIRECTORY\"}"
```

Copy the returned `id` into `SESSION_ID`, then run a command:

```sh
SESSION_ID='paste-session-id-here'
curl -sS -X POST "http://localhost:8080/sessions/$SESSION_ID/commands" \
  -H "X-API-Key: $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"command":"echo","args":["hello from the fixture"]}'
```

The local executor accepts only these operations: `echo` with bounded non-flag arguments, `go version`, `git status --short`, and `git rev-parse --short HEAD`. It does not invoke a shell. Captured output is limited to 64 KiB. A disallowed command returns an error.

### Submit and poll a background job

Jobs run through the same limited local executor and must also use a directory inside `CODE_DIRECTORY`.

```sh
curl -sS -X POST http://localhost:8080/jobs \
  -H "X-API-Key: $API_KEY" \
  -H 'Content-Type: application/json' \
  -d "{\"directory\":\"$CODE_DIRECTORY\",\"command\":\"echo\",\"args\":[\"background hello\"]}"
```

The response is `202 Accepted` with a job ID. Use that ID to poll:

```sh
JOB_ID='paste-job-id-here'
curl -sS -H "X-API-Key: $API_KEY" "http://localhost:8080/jobs/$JOB_ID"
```

Job records are saved at `JOB_STORAGE_PATH`; queued jobs are recovered after a gateway restart.

### Ask a codebase question over MCP

Configure an MCP client with this Streamable HTTP server URL:

```text
http://localhost:8080/codemcp
```

Set the client header `X-API-Key` to the value of `API_KEY`. The server offers one tool, `query_codebase`, with a `query` string. It sends that question to the OpenCode server using the `code-searcher` agent and the configured workspace. The query limit is 4,000 characters. The gateway removes reasoning parts from the returned response.

## Configuration reference

| Variable | Default | Purpose |
| --- | --- | --- |
| `PORT` | `8080` | Gateway listen port. |
| `UPSTREAM_URL` | `http://localhost:9090` | HTTP proxy target and readiness-check target. The target must serve `/health` for readiness to pass. |
| `OPENCODE_URL` | `UPSTREAM_URL` | OpenCode API base URL used by `/command` and `/codemcp`. |
| `CODE_DIRECTORY` | Current working directory | Existing absolute workspace root for persisted sessions, jobs, and MCP queries. |
| `API_KEY` | Required | Shared key required on every non-health route. |
| `PROXY_TIMEOUT` | `2s` | Maximum duration for proxied requests. |
| `COMMAND_TIMEOUT` | `2m` | Command and MCP query deadline. |
| `COMMAND_CONCURRENCY` | `2` | Maximum simultaneous local command executions across synchronous commands and jobs. |
| `SESSION_STORAGE_PATH` | `data/sessions.json` | JSON session metadata snapshot. |
| `JOB_STORAGE_PATH` | `data/jobs.json` | JSON background-job snapshot. |

## Route reference

| Method and path | API key | Behavior |
| --- | --- | --- |
| `GET /health`, `GET /live`, `GET /ready` | No | Health, liveness, and upstream readiness checks. |
| `GET /proxy/*` and other proxy methods | Yes | Proxy to `UPSTREAM_URL` after removing the `/proxy` prefix. |
| `POST /sessions` | Yes | Create a persisted local session. |
| `GET /sessions/{id}` | Yes | Read session metadata. |
| `DELETE /sessions/{id}` | Yes | Delete session metadata. |
| `POST /sessions/{id}/commands` | Yes | Run an allowed local command in the session workspace. |
| `POST /jobs` | Yes | Queue an allowed local command. |
| `GET /jobs/{id}` | Yes | Read job status and result. |
| `POST /command`, `POST /session/command` | Yes | Forward a command request through an OpenCode session. |
| MCP Streamable HTTP `/codemcp` | Yes | Expose the `query_codebase` tool through OpenCode. |
| `GET /admin` | Yes | Example protected admin route. |

## Development checks

Run all tests and race checks from the repository root:

```sh
go test ./...
go test -race ./...
```

Build both local binaries with `make build`. Docker Compose deployment and repository synchronization are follow-on project stages and are not configured yet; see [`go-gateway-build-plan.md`](go-gateway-build-plan.md).
