package cli

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/stevenrodriguez/rewind/internal/sanitizer"
	"github.com/stevenrodriguez/rewind/internal/store"
)

// Pin runs `rewind pin --suite NAME CAPTURE_ID` and returns the exit code.
func Pin(args []string) int {
	fs := flag.NewFlagSet("pin", flag.ExitOnError)
	suiteName := fs.String("suite", "", "suite to add the capture to (created if it doesn't exist)")
	fs.Parse(args)

	// Flags must come before the capture ID: flag parsing stops at the first
	// argument that isn't a flag.
	if *suiteName == "" || fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: rewind pin --suite NAME CAPTURE_ID")
		return exitError
	}

	s, err := openStore()
	if err != nil {
		fmt.Fprintln(os.Stderr, "rewind pin:", err)
		return exitError
	}
	defer s.Close()

	tc, err := pinCapture(s, *suiteName, fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "rewind pin:", err)
		return exitError
	}

	fmt.Printf("Pinned %s to suite %q\n", tc.Name, *suiteName)
	return exitOK
}

// pinCapture copies a capture into a suite as a test case.
func pinCapture(s *store.Store, suiteName, captureID string) (store.TestCase, error) {
	c, err := s.GetCapture(captureID)
	if errors.Is(err, store.ErrNotFound) {
		return store.TestCase{}, fmt.Errorf("no capture with ID %q (captures are deleted after 24 hours)", captureID)
	}
	if err != nil {
		return store.TestCase{}, err
	}

	// Captures saved before the sanitizer was connected can still hold secrets,
	// and test cases are kept forever. Cleaning a clean capture changes nothing.
	c = sanitizer.Capture(c)

	// Check everything before creating the suite, so a refused capture doesn't
	// leave an empty suite behind.
	if c.Method != "GET" && c.Method != "HEAD" {
		return store.TestCase{}, fmt.Errorf("can't pin a %s request: only GET and HEAD are safe to replay", c.Method)
	}
	// "[]" is the column's default and also means there are no warnings.
	if c.WarningFlags != "" && c.WarningFlags != "[]" {
		return store.TestCase{}, fmt.Errorf(
			"can't pin an incomplete capture (%s): its response body wasn't saved, so there is nothing to compare against",
			c.WarningFlags)
	}

	suite, err := s.GetOrCreateSuite(suiteName)
	if err != nil {
		return store.TestCase{}, err
	}
	id, err := store.NewID()
	if err != nil {
		return store.TestCase{}, err
	}

	tc := store.TestCase{
		ID:                     id,
		SuiteID:                suite.ID,
		SourceCaptureID:        sql.NullString{String: c.ID, Valid: true},
		Name:                   requestName(c.Method, c.Path, c.QueryJSON),
		Method:                 c.Method,
		Path:                   c.Path,
		QueryJSON:              c.QueryJSON,
		ExpectedStatusCode:     c.Status_Code,
		ExpectedHeaders:        c.ResHeaders,
		ExpectedBody:           c.ResBody,
		ExpectedBaselineTTFBMs: c.TTFBMs,
		IgnoredJSONFields:      "[]",
		CreatedAt:              time.Now().UnixMilli(),
	}
	if err := s.InsertTestCase(tc); err != nil {
		return store.TestCase{}, err
	}
	return tc, nil
}
