package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestSuiteCaseAndRun(t *testing.T) {
	s := openTestStore(t)

	if _, err := s.GetSuite("checkout"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing suite: got %v, want ErrNotFound", err)
	}
	suite, err := s.GetOrCreateSuite("checkout")
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.GetOrCreateSuite("checkout")
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != suite.ID {
		t.Error("the same name should give the same suite")
	}
	if suite.AuthEnv != "REWIND_API_KEY" || suite.LatencyPct != 30 || suite.LatencyFloor != 15 {
		t.Errorf("unexpected defaults: %+v", suite)
	}

	insertCaptureAt(t, s, "cap", time.Now().Add(-48*time.Hour))
	want := TestCase{
		ID: "case", SuiteID: suite.ID, Name: "GET /", Method: "GET", Path: "/",
		SourceCaptureID:    sql.NullString{String: "cap", Valid: true},
		QueryJSON:          "{}",
		ExpectedStatusCode: 200, ExpectedHeaders: "{}",
		ExpectedBody:           sql.NullString{String: `{"a":1}`, Valid: true},
		ExpectedBaselineTTFBMs: 12, IgnoredJSONFields: "[]", CreatedAt: 1,
	}
	if err := s.InsertTestCase(want); err != nil {
		t.Fatal(err)
	}

	// Cleanup deletes the capture. The test case must survive, minus the link.
	if _, err := s.DeleteOldCaptures(t.Context(), time.Now().Add(-CaptureMaxAge)); err != nil {
		t.Fatal(err)
	}
	want.SourceCaptureID = sql.NullString{}
	cases, err := s.ListTestCases(suite.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 1 || cases[0] != want {
		t.Errorf("got %+v, want %+v", cases, want)
	}

	// The second result points at a case that doesn't exist, so the whole run
	// must be undone.
	run := TestRun{ID: "run", SuiteID: suite.ID, TargetURL: "http://x", Concurrency: 1, TotalCases: 1}
	good := TestResult{ID: "r1", RunID: "run", TestCaseID: "case", Passed: true, DiffJSON: "[]"}
	bad := TestResult{ID: "r2", RunID: "run", TestCaseID: "nope", DiffJSON: "[]"}
	if err := s.SaveRun(run, []TestResult{good, bad}); err == nil {
		t.Error("a result for an unknown case should fail")
	}
	if n := countRuns(t, s); n != 0 {
		t.Errorf("%d runs saved after a failure, want 0", n)
	}
	if err := s.SaveRun(run, []TestResult{good}); err != nil {
		t.Fatal(err)
	}
	if n := countRuns(t, s); n != 1 {
		t.Errorf("%d runs saved, want 1", n)
	}
}

func countRuns(t *testing.T, s *Store) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM test_runs").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A database made in Week 1 has no auth_env column. Opening it must add one and
// keep the existing rows.
func TestOpenUpgradesWeek1Database(t *testing.T) {
	path := filepath.Join(t.TempDir(), "week1.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(initSQL + `;INSERT INTO suites (id, name, created_at) VALUES ('s', 'old', 0);`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	for range 2 { // the second time, the column is already there
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		suite, err := s.GetSuite("old")
		s.Close()
		if err != nil {
			t.Fatal(err)
		}
		if suite.AuthEnv != "REWIND_API_KEY" {
			t.Errorf("auth_env = %q", suite.AuthEnv)
		}
	}
}
