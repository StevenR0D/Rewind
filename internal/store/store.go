package store

import (
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

//go:embed migrations/001_init.sql
var initSQL string

type Store struct {
	db *sql.DB
}

type Capture struct {
	ID           string
	StartedAt    int64
	Method       string
	Path         string
	QueryJSON    string
	Status_Code  int
	TTFBMs       int64
	DurationMs   int64
	ReqHeaders   string
	ResHeaders   string
	ReqBody      sql.NullString
	ResBody      sql.NullString
	WarningFlags string
	Fingerprint  string
}

func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	// SQLite allows one writer at a time. busy_timeout makes a second writer wait
	// up to 5 seconds for its turn instead of failing with "database is locked".
	// foreign_keys makes SQLite enforce the REFERENCES rules in the schema.
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	if _, err := db.Exec(initSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("run init migration: %w", err)
	}
	if err := addAuthEnvColumn(db); err != nil {
		db.Close()
		return nil, err
	}

	return &Store{db: db}, nil
}

// addAuthEnvColumn adds suites.auth_env if it isn't there yet. It can't go in
// 001_init.sql, because CREATE TABLE IF NOT EXISTS skips tables that already
// exist, so databases made in Week 1 would never get the column.
func addAuthEnvColumn(db *sql.DB) error {
	var count int
	err := db.QueryRow(
		`SELECT COUNT(*) FROM pragma_table_info('suites') WHERE name = 'auth_env'`,
	).Scan(&count)
	if err != nil {
		return fmt.Errorf("check auth_env column: %w", err)
	}
	if count > 0 {
		return nil
	}

	_, err = db.Exec(`ALTER TABLE suites ADD COLUMN auth_env TEXT NOT NULL DEFAULT 'REWIND_API_KEY'`)
	if err != nil {
		return fmt.Errorf("add auth_env column: %w", err)
	}
	return nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) InsertCapture(c Capture) error {
	const q = `
INSERT INTO captures (
	id, started_at, method, path, query_json,
	status_code, ttfb_ms, duration_ms,
	req_headers, res_headers,
	req_body, res_body,
	warning_flags, fingerprint
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`
	_, err := s.db.Exec(q,
		c.ID,
		c.StartedAt,
		c.Method,
		c.Path,
		c.QueryJSON,
		c.Status_Code,
		c.TTFBMs,
		c.DurationMs,
		c.ReqHeaders,
		c.ResHeaders,
		c.ReqBody,
		c.ResBody,
		c.WarningFlags,
		c.Fingerprint,
	)
	if err != nil {
		return fmt.Errorf("insert capture: %w", err)
	}
	return nil
}

func (s *Store) ListCaptures(limit int) ([]Capture, error) {
	if limit <= 0 {
		limit = 50
	}

	const q = `
SELECT
	id, started_at, method, path, query_json,
	status_code, ttfb_ms, duration_ms,
	req_headers, res_headers,
	req_body, res_body,
	warning_flags, fingerprint
FROM captures
ORDER BY started_at DESC
LIMIT ?
`
	rows, err := s.db.Query(q, limit)
	if err != nil {
		return nil, fmt.Errorf("list captures: %w", err)
	}
	defer rows.Close()

	var captures []Capture
	for rows.Next() {
		var c Capture
		if err := rows.Scan(
			&c.ID,
			&c.StartedAt,
			&c.Method,
			&c.Path,
			&c.QueryJSON,
			&c.Status_Code,
			&c.TTFBMs,
			&c.DurationMs,
			&c.ReqHeaders,
			&c.ResHeaders,
			&c.ReqBody,
			&c.ResBody,
			&c.WarningFlags,
			&c.Fingerprint,
		); err != nil {
			return nil, fmt.Errorf("scan capture: %w", err)
		}
		captures = append(captures, c)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate captures: %w", err)
	}

	return captures, nil
}
