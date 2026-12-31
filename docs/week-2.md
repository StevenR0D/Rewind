# Week 2: hiding secrets, fingerprints and cleanup

Nothing here is connected yet. The proxy still saves captures the Week 1 way,
**so secrets are not hidden until the `sanitizer.Capture` call below is added.**

## What was added

**Hiding secrets** (`internal/sanitizer/sanitizer.go`). `JSON` decodes a document,
walks through it, and replaces the value of any key whose name contains a word on
the denylist, such as `token` or `password`. Headers and query parameters are
stored as JSON too, so the same function cleans them.

- Empty and `null` secrets are kept, so a token that disappears still fails the diff.
- A body that isn't JSON can't be searched, so it isn't saved. The capture is
  flagged `omitted`.
- Matching is broad on purpose: `token_count` is hidden too. That means a diff
  can't see changes in it, but the opposite mistake would save a real secret.
- It only knows names. A secret under an unrelated name, like `"data": "sk_live_…"`,
  or inside the URL path is not caught. To cover more names, add to `secretWords`.

**Fingerprints** (`Fingerprint`, same file). The method, path and sorted names of
the query parameters, such as `GET /api/products?category&page`. The values are left
out, so `?category=books` and `?category=shoes` get the same fingerprint.

A fingerprint means "same kind of request", not "same request". To match the exact
same request, compare `query_json` as well.

**24-hour cleanup** (`internal/store/cleanup.go`). Deletes old captures 500 at a
time, and only from the `captures` table.

**One line in `store.Open`.** `busy_timeout` makes a second writer wait instead of
failing. Cleanup and the batch writer will both write, so they need it.

## Where the rest connects

In the batch writer, just before saving:

```go
capture = sanitizer.Capture(capture)
```

Pass it the raw query, headers and bodies. Do it in the writer, not in the proxy
handler, so it never slows down a request.

For cleanup, run this in its own goroutine at startup and then every hour or so.
Cancel `ctx` on shutdown:

```go
deleted, err := s.DeleteOldCaptures(ctx, time.Now().Add(-store.CaptureMaxAge))
```

## Review questions

1. Why does `Fingerprint` sort the parameter names?
2. Why does cleanup delete in batches instead of with one big `DELETE`?
3. Why must replay use the same `JSON` function on the live response?
