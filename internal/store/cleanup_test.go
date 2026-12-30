package store

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// openTestStore opens a new database in a folder that is deleted after the test.
func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestDeleteOldCaptures(t *testing.T) {
	s := openTestStore(t)
	cutoff := time.Now().Add(-CaptureMaxAge)

	// More than two batches of old captures, one exactly at the cutoff, one new.
	oldCount := cleanupBatchSize*2 + 1
	for i := range oldCount {
		insertCaptureAt(t, s, fmt.Sprintf("old-%d", i), cutoff.Add(-time.Millisecond))
	}
	insertCaptureAt(t, s, "at-cutoff", cutoff)
	insertCaptureAt(t, s, "new", time.Now())

	// Old rows in the other tables, which cleanup must leave alone.
	_, err := s.db.Exec(`
INSERT INTO suites (id, name, created_at) VALUES ('s1', 'suite', 0);
INSERT INTO test_cases (id, suite_id, name, method, path, expected_status_code, expected_baseline_ttfb_ms, created_at)
	VALUES ('c1', 's1', 'case', 'GET', '/', 200, 1, 0);
INSERT INTO test_runs (id, suite_id, target_url, total_cases, passed_cases, failed_cases, started_at)
	VALUES ('r1', 's1', 'http://x', 1, 1, 0, 0);
INSERT INTO test_results (id, run_id, test_case_id, actual_status_code, actual_ttfb_ms, passed, perf_regressed)
	VALUES ('t1', 'r1', 'c1', 200, 1, 1, 0);
`)
	if err != nil {
		t.Fatal(err)
	}

	deleted, err := s.DeleteOldCaptures(context.Background(), cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != int64(oldCount) {
		t.Errorf("deleted %d, want %d", deleted, oldCount)
	}

	want := map[string]int{"captures": 2, "suites": 1, "test_cases": 1, "test_runs": 1, "test_results": 1}
	for table, n := range want {
		var got int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != n {
			t.Errorf("%s has %d rows, want %d", table, got, n)
		}
	}
}

func insertCaptureAt(t *testing.T, s *Store, id string, at time.Time) {
	t.Helper()
	err := s.InsertCapture(Capture{ID: id, StartedAt: at.UnixMilli(), Method: "GET", Path: "/"})
	if err != nil {
		t.Fatal(err)
	}
}
