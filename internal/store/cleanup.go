package store

import (
	"context"
	"fmt"
	"time"
)

// CaptureMaxAge is how long a capture is kept.
const CaptureMaxAge = 24 * time.Hour

const cleanupBatchSize = 500

// DeleteOldCaptures deletes captures that started before cutoff and returns how
// many it deleted. It only ever deletes from the captures table.
//
// It works in small batches because SQLite allows one writer at a time. Each
// batch is its own short write, so new captures can be saved in between.
func (s *Store) DeleteOldCaptures(ctx context.Context, cutoff time.Time) (int64, error) {
	const q = `
DELETE FROM captures
WHERE id IN (
	SELECT id FROM captures
	WHERE started_at < ?
	LIMIT ?
)
`
	var total int64
	for {
		res, err := s.db.ExecContext(ctx, q, cutoff.UnixMilli(), cleanupBatchSize)
		if err != nil {
			return total, fmt.Errorf("delete old captures: %w", err)
		}
		deleted, err := res.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("count deleted captures: %w", err)
		}

		total += deleted
		if deleted < cleanupBatchSize {
			return total, nil // that was the last batch
		}
	}
}
