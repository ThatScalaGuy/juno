## What is Juno?

Juno is a small HTTP service that runs Scala code using `scala-cli` and returns the result. You send Scala source or a Scala script over HTTP, Juno executes it in a sandboxed process, and you fetch the output.

This README focuses on how to install, run, and use Juno as an end user. You do not need to understand or work with the Go source code.

## Requirements

- Go 1.22+ (only needed if you build from source)
- [scala-cli](https://scala-cli.virtuslab.org/) installed and available in `PATH`
- macOS, Linux, or any OS supported by Go and scala-cli

## Install and Run

### 1. Build the binary (from source)

Clone the repository and build the server:

```bash
git clone https://github.com/ThatScalaGuy/juno.git
cd juno
go mod tidy
go build -o juno ./cmd/server
```

### 2. Start the server

Start Juno with the default settings (port 8080):

```bash
./juno
```

Custom port:

```bash
PORT=3000 ./juno
```

Once running, the service exposes a simple HTTP API on `http://localhost:<port>`.

## Quick Start

### Run a Scala `@main` program

```bash
curl -X POST http://localhost:8080/ \
  -H "Content-Type: text/plain" \
  -d '@main def run() = println("Hello from Juno!")'
```

You receive a JSON response with a job ID:

```json
{ "id": "V1StGXR8_Z5jdHi6B-myT" }
```

Then fetch the result:

```bash
curl http://localhost:8080/V1StGXR8_Z5jdHi6B-myT
```

Example successful response:

```json
{
  "id": "V1StGXR8_Z5jdHi6B-myT",
  "kind": "source",
  "status": "succeeded",
  "stdoutLines": ["Hello from Juno!"],
  "stderrLines": [],
  "exitCode": 0,
  "startedAt": "2025-12-06T10:00:00Z",
  "completedAt": "2025-12-06T10:00:05Z"
}
```

### Run a Scala script (`.sc` style)

```bash
curl -X POST http://localhost:8080/ \
  -H "Content-Type: text/plain" \
  -H "X-Scala-Mode: script" \
  -d 'println("Hello from script!")'
```

The usage pattern is identical: POST to create a job, then GET by ID to read its output.

## HTTP API

### POST `/`

Submit Scala code for execution. Returns a job ID immediately; execution happens asynchronously.

**Request**

- Method: `POST`
- URL: `/`
- Headers:
  - `Content-Type: text/plain` (required)
  - `X-Scala-Mode: source | script` (optional, default `source`)
- Body: Scala code as plain text

**Scala modes**

| Mode     | File extension | Description                                    |
| -------- | -------------- | ---------------------------------------------- |
| `source` | `.scala`       | Standard Scala source with `@main` entry point |
| `script` | `.sc`          | Script with top-level statements allowed       |

**Response (202 Accepted)**

```json
{ "id": "<job-id>" }
```

### GET `/{id}`

Fetch the status and output of a previously submitted job.

**Request**

- Method: `GET`
- URL: `/{id}` (e.g. `/V1StGXR8_Z5jdHi6B-myT`)

**Response body**

```json
{
  "id": "<job-id>",
  "kind": "source",
  "status": "running | succeeded | failed | timeout",
  "stdoutLines": ["..."],
  "stderrLines": ["..."],
  "exitCode": 0,
  "startedAt": "2025-12-06T10:00:00Z",
  "completedAt": "2025-12-06T10:00:05Z"
}
```

**Status values**

- `running` – Job is currently executing
- `succeeded` – Completed successfully (`exitCode` = 0)
- `failed` – Execution failed (non-zero `exitCode` or error)
- `timeout` – Killed after exceeding the configured timeout

## Authentication and Rate Limiting

By default, Juno does not require authentication (any client can call the API).

You can enable simple token-based auth and per-token rate limiting using environment variables:

- `AUTH_TOKENS` – Comma-separated list of allowed tokens (e.g. `"token1,token2"`). When set, every request must send one of these tokens.
- `RATE_LIMIT_PER_SECOND` – Requests per second allowed per token (default `1.0`).
- `RATE_LIMIT_BURST` – Burst size per token (default `5`).

When auth is enabled, clients must set the `Authorization` header:

```bash
curl -X POST http://localhost:8080/ \
  -H "Authorization: Bearer my-token" \
  -H "Content-Type: text/plain" \
  -d '@main def run() = println("Hello")'
```

If the token is missing or invalid, Juno responds with `401 Unauthorized`.
If the rate limit is exceeded, Juno responds with `429 Too Many Requests`.

## Configuration

All configuration is done through environment variables. Typical users only need `PORT` and auth settings, but more advanced controls are available.

| Variable                | Default    | Description                                               |
| ----------------------- | ---------- | --------------------------------------------------------- |
| `PORT`                  | `8080`     | HTTP server port                                          |
| `JOB_TIMEOUT`           | `30m`      | Max execution time per job (`10m`, `1h`, etc.)            |
| `MAX_CODE_SIZE_BYTES`   | `102400`   | Max accepted Scala code size in bytes                     |
| `MAX_OUTPUT_SIZE_BYTES` | `10485760` | Max captured stdout/stderr per job in bytes               |
| `CLEANUP_INTERVAL`      | `5m`       | How often finished jobs are pruned                        |
| `JOB_RETENTION`         | `1h`       | How long finished jobs are kept before deletion           |
| `MAX_CONCURRENT_JOBS`   | `10`       | Maximum number of jobs that can run at the same time      |
| `AUTH_TOKENS`           | _empty_    | Comma-separated list of accepted bearer tokens (optional) |
| `RATE_LIMIT_PER_SECOND` | `1.0`      | Requests per second per token when auth is enabled        |
| `RATE_LIMIT_BURST`      | `5`        | Burst size per token for rate limiting                    |

## Limits and Behavior

- Maximum code size: **100KB** by default
- Maximum captured stdout/stderr: **10MB** each by default
- Execution timeout: **30 minutes** by default
- Jobs are removed after the retention period (default 1 hour)
- A fixed number of jobs can run in parallel (default 10)

You can adjust all of these via the environment variables above.

## Troubleshooting

- **Requests fail with 401** – Make sure `AUTH_TOKENS` is set on the server and you are sending `Authorization: Bearer <token>`.
- **Requests fail with 429** – Your client exceeded the per-token rate limit; slow down or raise `RATE_LIMIT_PER_SECOND` / `RATE_LIMIT_BURST`.
- **Jobs stay in `running`** – Check that `scala-cli` is installed and available in `PATH` for the server process.
- **No output captured** – Ensure your Scala program writes to standard output or error; Juno only returns what the process prints.

## License

MIT
