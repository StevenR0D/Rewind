package store

import (
	"database/sql"
	"fmt"
)

// TestRun is one run of a whole suite.
type TestRun struct {
	ID          string
	SuiteID     string
	TargetURL   string
	Concurrency int
	TotalCases  int
	PassedCases int
	FailedCases int
	StartedAt   int64
	FinishedAt  int64
}

// TestResult is how one test case did in a run.
type TestResult struct {
	ID               string
	RunID            string
	TestCaseID       string
	ActualStatusCode int // 0 when the request itself failed
	ActualTTFBMs     int64
	ActualBody       sql.NullString
	Passed           bool
	PerfRegressed    bool
	DiffJSON         string
}

// SaveRun saves a finished run and all its results in one transaction, so a
// crash halfway through can't leave a run with only some of its results.
func (s *Store) SaveRun(run TestRun, results []TestResult) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	// Undoes everything if we return early. After Commit it does nothing.
	defer tx.Rollback()

	const insertRun = `
INSERT INTO test_runs (
	id, suite_id, target_url, concurrency,
	total_cases, passed_cases, failed_cases,
	started_at, finished_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
`
	_, err = tx.Exec(insertRun,
		run.ID, run.SuiteID, run.TargetURL, run.Concurrency,
		run.TotalCases, run.PassedCases, run.FailedCases,
		run.StartedAt, run.FinishedAt,
	)
	if err != nil {
		return fmt.Errorf("insert test run: %w", err)
	}

	const insertResult = `
INSERT INTO test_results (
	id, run_id, test_case_id,
	actual_status_code, actual_ttfb_ms, actual_body,
	passed, perf_regressed, diff_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
`
	for _, r := range results {
		_, err := tx.Exec(insertResult,
			r.ID, r.RunID, r.TestCaseID,
			r.ActualStatusCode, r.ActualTTFBMs, r.ActualBody,
			r.Passed, r.PerfRegressed, r.DiffJSON,
		)
		if err != nil {
			return fmt.Errorf("insert test result: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit test run: %w", err)
	}
	return nil
}
