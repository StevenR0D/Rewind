# Week 3: suites, `rewind pin` and `rewind test`

`rewind pin` works. **`rewind test` can't replay anything yet:** it stops with "the
replay runner isn't written yet" until `replay.Run` is written. The JSON diff and
latency check are also still to be written.

This branch is built on `week-2`, because pinning uses the sanitizer.

## What was added

**Database functions** (`internal/store/suites.go`, `runs.go`). Most follow the same
pattern as `InsertCapture`. Two are different:

- `GetOrCreateSuite` uses `ON CONFLICT DO NOTHING`, so asking twice is harmless.
- `SaveRun` uses a transaction: the run and all its results are saved, or none are.

**Two changes in `store.Open`.** Foreign keys are now enforced. The `auth_env` column
is added to `suites` if it's missing, so existing databases keep working.

**`rewind pin`** (`internal/cli/pin.go`). Copies a capture into a suite. It refuses
anything that isn't GET or HEAD, and any capture whose body wasn't saved. It cleans
the capture again first, because captures made before the sanitizer was connected
may hold secrets.

**`rewind test`** (`internal/cli/test.go`). Loads the suite, calls `replay.Run`, saves
the results and prints them in color. The exit code is 0 for a pass, 1 for a
regression, and 2 if it couldn't run. An empty suite is an error, not a pass.

## Where the rest connects

Write the body of `Run` in `internal/replay/replay.go`. The comment above it lists
what it needs to do. Return one `Result` per case, in the same order, and the rest
already works. The diff should produce the `diff.Change` values in
`internal/diff/change.go`.

`Result.Passed()` decides pass or fail in one place. `Run` only fills in the facts.

## Gaps to know about

- **Finding a capture ID.** Nothing prints it yet. Adding the ID to the proxy's log
  line would fix that. Until then:

  ```bash
  sqlite3 ~/.rewind/rewind.db "SELECT id, method, path FROM captures ORDER BY started_at DESC LIMIT 10"
  ```

- **Ignored fields.** The columns exist, but no command sets them.
- **The latency baseline is one measurement**, taken from the capture. The design
  compares medians on both sides, so that belongs with the latency check.

## Review questions

1. Why does `SaveRun` use a transaction when `InsertCapture` doesn't?
2. What happens to a test case when cleanup deletes the capture it came from?
3. Why does `rewind test` compare the number of results with the number of cases?
