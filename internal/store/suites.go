package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound means the row asked for doesn't exist.
var ErrNotFound = errors.New("not found")

// Suite is a named group of test cases.
type Suite struct {
	ID                string
	Name              string
	Description       string
	IgnoredJSONFields string // JSON list of paths, such as ["$.meta.request_id"]
	AuthEnv           string // name of the environment variable holding the API key
	LatencyPct        float64
	LatencyFloor      int64
	CreatedAt         int64
}

// TestCase is a saved request and the response we expect from it.
type TestCase struct {
	ID                     string
	SuiteID                string
	SourceCaptureID        sql.NullString // becomes NULL when cleanup deletes the capture
	Name                   string
	Method                 string
	Path                   string
	QueryJSON              string
	ExpectedStatusCode     int
	ExpectedHeaders        string
	ExpectedBody           sql.NullString
	ExpectedBaselineTTFBMs int64
	IgnoredJSONFields      string // JSON list, used as well as the suite's list
	CreatedAt              int64
}

// NewID returns a UUIDv7. These start with the time, so newer IDs sort last.
func NewID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("create id: %w", err)
	}
	return id.String(), nil
}

// GetCapture finds one capture. It returns ErrNotFound if there isn't one.
func (s *Store) GetCapture(id string) (Capture, error) {
	const q = `
SELECT
	id, started_at, method, path, query_json,
	status_code, ttfb_ms, duration_ms,
	req_headers, res_headers,
	req_body, res_body,
	warning_flags, fingerprint
FROM captures
WHERE id = ?
`
	var c Capture
	err := s.db.QueryRow(q, id).Scan(
		&c.ID, &c.StartedAt, &c.Method, &c.Path, &c.QueryJSON,
		&c.Status_Code, &c.TTFBMs, &c.DurationMs,
		&c.ReqHeaders, &c.ResHeaders,
		&c.ReqBody, &c.ResBody,
		&c.WarningFlags, &c.Fingerprint,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Capture{}, ErrNotFound
	}
	if err != nil {
		return Capture{}, fmt.Errorf("get capture: %w", err)
	}
	return c, nil
}

// GetSuite finds a suite by name. It returns ErrNotFound if there isn't one.
func (s *Store) GetSuite(name string) (Suite, error) {
	const q = `
SELECT id, name, description, ignored_json_fields, auth_env,
	latency_pct, latency_floor, created_at
FROM suites
WHERE name = ?
`
	var suite Suite
	err := s.db.QueryRow(q, name).Scan(
		&suite.ID, &suite.Name, &suite.Description, &suite.IgnoredJSONFields, &suite.AuthEnv,
		&suite.LatencyPct, &suite.LatencyFloor, &suite.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Suite{}, ErrNotFound
	}
	if err != nil {
		return Suite{}, fmt.Errorf("get suite: %w", err)
	}
	return suite, nil
}

// GetOrCreateSuite returns the suite with this name, creating it first if
// needed. The other columns get their defaults from the schema.
func (s *Store) GetOrCreateSuite(name string) (Suite, error) {
	id, err := NewID()
	if err != nil {
		return Suite{}, err
	}

	const q = `
INSERT INTO suites (id, name, created_at) VALUES (?, ?, ?)
ON CONFLICT (name) DO NOTHING
`
	if _, err := s.db.Exec(q, id, name, time.Now().UnixMilli()); err != nil {
		return Suite{}, fmt.Errorf("create suite: %w", err)
	}
	return s.GetSuite(name)
}

// InsertTestCase saves a test case.
func (s *Store) InsertTestCase(tc TestCase) error {
	const q = `
INSERT INTO test_cases (
	id, suite_id, source_capture_id, name,
	method, path, query_json,
	expected_status_code, expected_headers, expected_body,
	expected_baseline_ttfb_ms, ignored_json_fields, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`
	_, err := s.db.Exec(q,
		tc.ID, tc.SuiteID, tc.SourceCaptureID, tc.Name,
		tc.Method, tc.Path, tc.QueryJSON,
		tc.ExpectedStatusCode, tc.ExpectedHeaders, tc.ExpectedBody,
		tc.ExpectedBaselineTTFBMs, tc.IgnoredJSONFields, tc.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert test case: %w", err)
	}
	return nil
}

// ListTestCases returns a suite's test cases, oldest first.
func (s *Store) ListTestCases(suiteID string) ([]TestCase, error) {
	const q = `
SELECT
	id, suite_id, source_capture_id, name,
	method, path, query_json,
	expected_status_code, expected_headers, expected_body,
	expected_baseline_ttfb_ms, ignored_json_fields, created_at
FROM test_cases
WHERE suite_id = ?
ORDER BY created_at, id
`
	rows, err := s.db.Query(q, suiteID)
	if err != nil {
		return nil, fmt.Errorf("list test cases: %w", err)
	}
	defer rows.Close()

	var cases []TestCase
	for rows.Next() {
		var tc TestCase
		if err := rows.Scan(
			&tc.ID, &tc.SuiteID, &tc.SourceCaptureID, &tc.Name,
			&tc.Method, &tc.Path, &tc.QueryJSON,
			&tc.ExpectedStatusCode, &tc.ExpectedHeaders, &tc.ExpectedBody,
			&tc.ExpectedBaselineTTFBMs, &tc.IgnoredJSONFields, &tc.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan test case: %w", err)
		}
		cases = append(cases, tc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate test cases: %w", err)
	}
	return cases, nil
}
