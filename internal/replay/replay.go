// Package replay sends saved requests again and compares the answers.
package replay

import (
	"context"
	"errors"

	"github.com/stevenrodriguez/rewind/internal/diff"
	"github.com/stevenrodriguez/rewind/internal/store"
)

// ErrNotWritten is returned until Run is written.
var ErrNotWritten = errors.New("the replay runner isn't written yet (internal/replay/replay.go)")

// Options is what `rewind test` passes to Run.
type Options struct {
	TargetURL   string
	Concurrency int    // at least 1
	APIKey      string // real key to use where the saved query says [REDACTED]; may be empty
}

// Result is what Run found out about one test case.
type Result struct {
	Case          store.TestCase
	StatusCode    int
	TTFBMs        int64  // median over several requests
	Body          []byte // after sanitizer.JSON
	Changes       []diff.Change
	PerfRegressed bool
	Err           error // set when the request itself failed, such as connection refused
}

// Passed reports whether the live response matched the baseline.
func (r Result) Passed() bool {
	return r.Err == nil &&
		r.StatusCode == r.Case.ExpectedStatusCode &&
		len(r.Changes) == 0 &&
		!r.PerfRegressed
}

// Run replays every case and returns one Result per case, in the same order.
// One failed request goes in that Result's Err. Return an error only when the
// whole run can't continue.
//
// TODO: write this. It needs:
//   - a worker pool that sends at most opts.Concurrency requests at once
//   - the real API key put back into the query
//   - sanitizer.JSON on each live body before comparing
//   - the JSON diff, using the ignored fields of both the suite and the case
//   - the latency check, using suite.LatencyPct and suite.LatencyFloor
func Run(ctx context.Context, suite store.Suite, cases []store.TestCase, opts Options) ([]Result, error) {
	return nil, ErrNotWritten
}
