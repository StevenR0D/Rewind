-- Rewind SQLite (WAL Mode) Initial Schema

PRAGMA journal_mode = WAL;

CREATE TABLE IF NOT EXISTS captures (
    id           TEXT PRIMARY KEY,          -- UUIDv7
    started_at   INTEGER NOT NULL,          -- Unix epoch ms
    method       TEXT NOT NULL,
    path         TEXT NOT NULL,
    query_json   TEXT NOT NULL DEFAULT '{}',
    status_code       INTEGER NOT NULL,
    ttfb_ms      INTEGER NOT NULL,
    duration_ms  INTEGER NOT NULL,
    req_headers  TEXT NOT NULL DEFAULT '{}',
    res_headers  TEXT NOT NULL DEFAULT '{}',
    req_body     TEXT,
    res_body     TEXT,
    warning_flags        TEXT NOT NULL DEFAULT '[]',
    fingerprint  TEXT NOT NULL -- method, path and sorted query names, such as GET /api/products?category&page
);

CREATE INDEX IF NOT EXISTS idx_captures_started ON captures(started_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_captures_status ON captures(status_code, started_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_captures_fingerprint ON captures(fingerprint);

CREATE TABLE IF NOT EXISTS suites (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    description     TEXT NOT NULL DEFAULT '',
    ignored_json_fields    TEXT NOT NULL DEFAULT '[]',
    latency_pct     REAL NOT NULL DEFAULT 30.0,
    latency_floor   INTEGER NOT NULL DEFAULT 15,
    created_at      INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS test_cases (
    id                  TEXT PRIMARY KEY,
    suite_id            TEXT NOT NULL REFERENCES suites(id) ON DELETE CASCADE,
    source_capture_id   TEXT REFERENCES captures(id) ON DELETE SET NULL,
    name                TEXT NOT NULL,
    method              TEXT NOT NULL CHECK (method IN ('GET', 'HEAD')),
    path                TEXT NOT NULL,
    query_json          TEXT NOT NULL DEFAULT '{}',
    expected_status_code     INTEGER NOT NULL,
    expected_headers    TEXT NOT NULL DEFAULT '{}',
    expected_body       TEXT,
    expected_baseline_ttfb_ms    INTEGER NOT NULL,
    ignored_json_fields    TEXT NOT NULL DEFAULT '[]',
    created_at          INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_test_cases_suite ON test_cases(suite_id);

CREATE TABLE IF NOT EXISTS test_runs (
    id              TEXT PRIMARY KEY,
    suite_id        TEXT NOT NULL REFERENCES suites(id) ON DELETE CASCADE,
    target_url      TEXT NOT NULL,
    concurrency     INTEGER NOT NULL DEFAULT 4, --how many test we run at once
    total_cases     INTEGER NOT NULL,
    passed_cases    INTEGER NOT NULL,
    failed_cases    INTEGER NOT NULL,
    started_at      INTEGER NOT NULL,
    finished_at     INTEGER
);

CREATE INDEX IF NOT EXISTS idx_test_runs_suite ON test_runs(suite_id, started_at DESC);

CREATE TABLE IF NOT EXISTS test_results (
    id              TEXT PRIMARY KEY,
    run_id          TEXT NOT NULL REFERENCES test_runs(id) ON DELETE CASCADE,
    test_case_id    TEXT NOT NULL REFERENCES test_cases(id) ON DELETE CASCADE,
    actual_status_code   INTEGER NOT NULL,
    actual_ttfb_ms  INTEGER NOT NULL,
    actual_body     TEXT,
    passed          INTEGER NOT NULL CHECK (passed IN (0, 1)),
    perf_regressed  INTEGER NOT NULL CHECK (perf_regressed IN (0, 1)),
    diff_json       TEXT NOT NULL DEFAULT '[]'
);

CREATE INDEX IF NOT EXISTS idx_test_results_run ON test_results(run_id);
