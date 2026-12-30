package cli

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stevenrodriguez/rewind/internal/diff"
	"github.com/stevenrodriguez/rewind/internal/replay"
	"github.com/stevenrodriguez/rewind/internal/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func addCapture(t *testing.T, s *store.Store, c store.Capture) {
	t.Helper()
	if err := s.InsertCapture(c); err != nil {
		t.Fatal(err)
	}
}

func jsonBody(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

func TestPinHidesSecrets(t *testing.T) {
	s := openTestStore(t)
	addCapture(t, s, store.Capture{
		ID: "c1", Method: "GET", Path: "/items", Status_Code: 200, TTFBMs: 9,
		QueryJSON: `{"api_key":["hunter2"],"cat":["books"]}`,
		ResBody:   jsonBody(`{"id":1,"token":"hunter2"}`),
	})

	if _, err := pinCapture(s, "checkout", "c1"); err != nil {
		t.Fatal(err)
	}
	suite, err := s.GetSuite("checkout")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := s.ListTestCases(suite.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 1 {
		t.Fatalf("%d cases, want 1", len(cases))
	}

	tc := cases[0]
	if want := "GET /items?api_key=[REDACTED]&cat=books"; tc.Name != want {
		t.Errorf("name = %q, want %q", tc.Name, want)
	}
	if want := `{"id":1,"token":"[REDACTED]"}`; tc.ExpectedBody.String != want {
		t.Errorf("body = %s, want %s", tc.ExpectedBody.String, want)
	}
	if tc.ExpectedStatusCode != 200 || tc.ExpectedBaselineTTFBMs != 9 {
		t.Errorf("status or baseline not copied: %+v", tc)
	}
}

func TestPinRefuses(t *testing.T) {
	s := openTestStore(t)
	addCapture(t, s, store.Capture{ID: "post", Method: "POST", Path: "/"})
	addCapture(t, s, store.Capture{ID: "truncated", Method: "GET", Path: "/", WarningFlags: "truncated"})
	addCapture(t, s, store.Capture{ID: "html", Method: "GET", Path: "/", ResBody: jsonBody("<html>")})

	tests := []struct{ id, wantErr string }{
		{"missing", "no capture"},
		{"post", "only GET and HEAD"},
		{"truncated", "incomplete capture (truncated)"},
		{"html", "incomplete capture (omitted)"},
	}
	for _, tt := range tests {
		_, err := pinCapture(s, "checkout", tt.id)
		if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("%s: got %v, want an error containing %q", tt.id, err, tt.wantErr)
		}
	}
	if _, err := s.GetSuite("checkout"); !errors.Is(err, store.ErrNotFound) {
		t.Error("a refused capture should not create the suite")
	}
}

func TestSuitePassAndFail(t *testing.T) {
	s := openTestStore(t)
	addCapture(t, s, store.Capture{ID: "c1", Method: "GET", Path: "/a", Status_Code: 200, ResBody: jsonBody(`{}`)})
	addCapture(t, s, store.Capture{ID: "c2", Method: "GET", Path: "/b", Status_Code: 200, ResBody: jsonBody(`{}`)})
	for _, id := range []string{"c1", "c2"} {
		if _, err := pinCapture(s, "checkout", id); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("REWIND_API_KEY", "real-key")

	// A stand-in for replay.Run. Everything passes except what breakCase changes.
	fake := func(breakCase func(*replay.Result)) runFunc {
		return func(_ context.Context, _ store.Suite, cases []store.TestCase, opts replay.Options) ([]replay.Result, error) {
			if opts.APIKey != "real-key" {
				t.Errorf("API key = %q", opts.APIKey)
			}
			var results []replay.Result
			for _, tc := range cases {
				results = append(results, replay.Result{Case: tc, StatusCode: 200, Body: []byte(`{}`)})
			}
			breakCase(&results[1])
			return results, nil
		}
	}

	tests := []struct {
		name      string
		breakCase func(*replay.Result)
		wantPass  bool
		wantText  string
	}{
		{"all pass", func(r *replay.Result) {}, true, "2 passed, 0 failed"},
		{"status", func(r *replay.Result) { r.StatusCode = 500 }, false, "~ status 200 -> 500"},
		{"slow", func(r *replay.Result) { r.PerfRegressed = true }, false, "~ slower"},
		{"request failed", func(r *replay.Result) { r.Err = errors.New("connection refused") }, false, "connection refused"},
		{"changed", func(r *replay.Result) {
			r.Changes = []diff.Change{{Kind: diff.Removed, Path: "$.price", Old: "2400"}}
		}, false, "- $.price  2400 (removed)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			passed, err := testSuite(s, "checkout", replay.Options{Concurrency: 1}, fake(tt.breakCase), printer{out: &out})
			if err != nil {
				t.Fatal(err)
			}
			if passed != tt.wantPass {
				t.Errorf("passed = %v, want %v", passed, tt.wantPass)
			}
			if !strings.Contains(out.String(), tt.wantText) {
				t.Errorf("output is missing %q:\n%s", tt.wantText, out.String())
			}
		})
	}
}

func TestSuiteThatCannotRunIsAnError(t *testing.T) {
	s := openTestStore(t)
	noResults := func(context.Context, store.Suite, []store.TestCase, replay.Options) ([]replay.Result, error) {
		return nil, nil
	}

	try := func(wantErr string) {
		t.Helper()
		passed, err := testSuite(s, "checkout", replay.Options{}, noResults, printer{out: &bytes.Buffer{}})
		if passed || err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Errorf("passed = %v, err = %v, want an error containing %q", passed, err, wantErr)
		}
	}

	try("no suite named")

	if _, err := s.GetOrCreateSuite("checkout"); err != nil {
		t.Fatal(err)
	}
	try("no test cases")

	addCapture(t, s, store.Capture{ID: "c1", Method: "GET", Path: "/"})
	if _, err := pinCapture(s, "checkout", "c1"); err != nil {
		t.Fatal(err)
	}
	try("0 results for 1 test cases")
}

func TestPrinterColor(t *testing.T) {
	if got := (printer{color: true}).paint(red, "FAIL"); got != "\033[31mFAIL\033[0m" {
		t.Errorf("got %q", got)
	}
	if got := (printer{}).paint(red, "FAIL"); got != "FAIL" {
		t.Errorf("got %q", got)
	}
}
