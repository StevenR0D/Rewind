# Rewind

Zero-config local reverse proxy and automated API regression testing tool for read-only (`GET`/`HEAD`) JSON REST APIs.

## Quick Start

```bash
# 1. Start the local fixture API (:3000)
make run-fixture

# 2. Start Rewind proxy (:8080) & Control API (:9090)
make run-proxy

# 3. Run a regression test suite
./bin/rewind test --suite checkout-read-v1 --concurrency 4
```

## Project Layout

- `cmd/rewind` — Main CLI & server entrypoint
- `cmd/fixture` — Deterministic local test API (healthy, slow, 500, renamed-key routes)
- `internal/proxy` — Loopback HTTP reverse proxy with bounded body teeing & TTFB timing
- `internal/queue` — Bounded 256-slot channel, atomic 16 MiB byte budget, batch writers
- `internal/sanitizer` — Default denylist redaction & SHA-256 request fingerprinting
- `internal/store` — SQLite (WAL mode) schema, migrations, and cursor pagination
- `internal/diff` — Recursive JSON diff engine (`missing` vs `null`, `ignore_paths`, float epsilon)
- `internal/replay` — Bounded concurrent `GET`/`HEAD` replay runner
- `internal/api` — Frozen Control API (`:9090`) JSON contract
- `internal/sse` — Server-Sent Events broker
- `internal/cli` — `rewind start` / `rewind test` commands and colorized diff output
- `web` — Optional UI slot (for future LLM-scaffolded React/HTMX frontend via `go:embed`)
- `benchmarks` — k6 load test scripts (direct vs. sync vs. async)
