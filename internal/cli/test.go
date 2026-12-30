package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/stevenrodriguez/rewind/internal/diff"
	"github.com/stevenrodriguez/rewind/internal/replay"
	"github.com/stevenrodriguez/rewind/internal/sanitizer"
	"github.com/stevenrodriguez/rewind/internal/store"
)

// runFunc has the same shape as replay.Run, so tests can pass in a fake.
type runFunc func(context.Context, store.Suite, []store.TestCase, replay.Options) ([]replay.Result, error)

// Test runs `rewind test --suite NAME` and returns the exit code.
func Test(args []string) int {
	fs := flag.NewFlagSet("test", flag.ExitOnError)
	suiteName := fs.String("suite", "", "suite to run")
	target := fs.String("target", "http://127.0.0.1:3000", "API to send the requests to")
	concurrency := fs.Int("concurrency", 4, "how many requests to send at once")
	fs.Parse(args)

	if *suiteName == "" || *concurrency < 1 || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: rewind test --suite NAME [--target URL] [--concurrency N]")
		return exitError
	}

	s, err := openStore()
	if err != nil {
		fmt.Fprintln(os.Stderr, "rewind test:", err)
		return exitError
	}
	defer s.Close()

	opts := replay.Options{TargetURL: *target, Concurrency: *concurrency}
	p := printer{out: os.Stdout, color: useColor(os.Stdout)}

	allPassed, err := testSuite(s, *suiteName, opts, replay.Run, p)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rewind test:", err)
		return exitError
	}
	if !allPassed {
		return exitRegression
	}
	return exitOK
}

// testSuite loads a suite, runs it, saves the results and prints them.
func testSuite(s *store.Store, suiteName string, opts replay.Options, run runFunc, p printer) (bool, error) {
	suite, err := s.GetSuite(suiteName)
	if errors.Is(err, store.ErrNotFound) {
		return false, fmt.Errorf("no suite named %q", suiteName)
	}
	if err != nil {
		return false, err
	}

	cases, err := s.ListTestCases(suite.ID)
	if err != nil {
		return false, err
	}
	// Running nothing would look like a pass, so treat it as a mistake.
	if len(cases) == 0 {
		return false, fmt.Errorf("suite %q has no test cases", suiteName)
	}

	opts.APIKey = os.Getenv(suite.AuthEnv)

	startedAt := time.Now()
	results, err := run(context.Background(), suite, cases, opts)
	if err != nil {
		return false, err
	}
	// Without this check, a case the runner skipped would never be noticed.
	if len(results) != len(cases) {
		return false, fmt.Errorf("runner returned %d results for %d test cases", len(results), len(cases))
	}

	failed, err := saveResults(s, suite, opts, startedAt, results)
	if err != nil {
		return false, err
	}

	p.results(opts.TargetURL, results)
	return failed == 0, nil
}

// saveResults stores the run and returns how many cases failed.
func saveResults(s *store.Store, suite store.Suite, opts replay.Options, startedAt time.Time, results []replay.Result) (int, error) {
	runID, err := store.NewID()
	if err != nil {
		return 0, err
	}

	failed := 0
	var rows []store.TestResult
	for _, r := range results {
		if !r.Passed() {
			failed++
		}

		id, err := store.NewID()
		if err != nil {
			return 0, err
		}

		changes := r.Changes
		if changes == nil {
			changes = []diff.Change{} // save "[]" instead of "null"
		}
		diffJSON, err := json.Marshal(changes)
		if err != nil {
			return 0, fmt.Errorf("write diff: %w", err)
		}

		// The runner should have cleaned the body already. Clean it again here,
		// because this is the last step before it reaches the disk.
		var body sql.NullString
		if clean, err := sanitizer.JSON(r.Body); err == nil && len(clean) > 0 {
			body = sql.NullString{String: string(clean), Valid: true}
		}

		rows = append(rows, store.TestResult{
			ID:               id,
			RunID:            runID,
			TestCaseID:       r.Case.ID,
			ActualStatusCode: r.StatusCode,
			ActualTTFBMs:     r.TTFBMs,
			ActualBody:       body,
			Passed:           r.Passed(),
			PerfRegressed:    r.PerfRegressed,
			DiffJSON:         string(diffJSON),
		})
	}

	run := store.TestRun{
		ID:          runID,
		SuiteID:     suite.ID,
		TargetURL:   opts.TargetURL,
		Concurrency: opts.Concurrency,
		TotalCases:  len(results),
		PassedCases: len(results) - failed,
		FailedCases: failed,
		StartedAt:   startedAt.UnixMilli(),
		FinishedAt:  time.Now().UnixMilli(),
	}
	return failed, s.SaveRun(run, rows)
}

// Terminal color codes.
const (
	red    = "\033[31m"
	green  = "\033[32m"
	yellow = "\033[33m"
	reset  = "\033[0m"
)

type printer struct {
	out   io.Writer
	color bool
}

// useColor is true for a real terminal. In a file or a pipe the color codes
// would show up as junk. NO_COLOR is a common way for users to turn color off.
func useColor(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0 && os.Getenv("NO_COLOR") == ""
}

func (p printer) paint(color, text string) string {
	if !p.color {
		return text
	}
	return color + text + reset
}

// results prints one line per case, with the reasons under each failure.
func (p printer) results(target string, results []replay.Result) {
	fmt.Fprintf(p.out, "[%d/%d] replayed against %s\n", len(results), len(results), target)

	failed := 0
	for _, r := range results {
		label := p.paint(green, "PASS")
		if !r.Passed() {
			label = p.paint(red, "FAIL")
			failed++
		}

		if r.Err != nil {
			fmt.Fprintf(p.out, "%s  %s\n      request failed: %v\n", label, r.Case.Name, r.Err)
			continue
		}

		fmt.Fprintf(p.out, "%s  %-32s %d  (median %dms -> %dms)\n",
			label, r.Case.Name, r.StatusCode, r.Case.ExpectedBaselineTTFBMs, r.TTFBMs)

		if r.StatusCode != r.Case.ExpectedStatusCode {
			fmt.Fprintln(p.out, "      "+p.paint(yellow,
				fmt.Sprintf("~ status %d -> %d", r.Case.ExpectedStatusCode, r.StatusCode)))
		}
		if r.PerfRegressed {
			fmt.Fprintln(p.out, "      "+p.paint(yellow, "~ slower than the baseline allows"))
		}
		for _, c := range r.Changes {
			fmt.Fprintln(p.out, "      "+p.change(c))
		}
	}

	fmt.Fprintf(p.out, "\n%d passed, %d failed\n", len(results)-failed, failed)
}

func (p printer) change(c diff.Change) string {
	switch c.Kind {
	case diff.Removed:
		return p.paint(red, fmt.Sprintf("- %s  %s (removed)", c.Path, c.Old))
	case diff.Added:
		return p.paint(green, fmt.Sprintf("+ %s  %s (added)", c.Path, c.New))
	default:
		return p.paint(yellow, fmt.Sprintf("~ %s  %s -> %s", c.Path, c.Old, c.New))
	}
}
