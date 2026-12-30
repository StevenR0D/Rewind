// Package sanitizer hides secrets before anything is saved to disk, and
// fingerprints requests so repeats can be spotted.
package sanitizer

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"

	"github.com/stevenrodriguez/rewind/internal/store"
)

// Redacted replaces every secret value.
const Redacted = "[REDACTED]"

// secretWords is the denylist. A name is treated as secret if it contains any
// of these, so "token" also covers "access_token" and "refreshToken".
const secretWords = `authorization|cookie|password|token|secret|api[-_]?key`

var (
	// secretName matches a JSON key, header name or query parameter name.
	secretName = regexp.MustCompile(`(?i)` + secretWords)

	// secretInURL matches a secret inside a link, such as "/items?api_key=abc".
	// Group 1 is everything up to the "=", which we keep.
	secretInURL = regexp.MustCompile(
		`(?i)([?&][^=&#\s]*(?:` + secretWords + `)[^=&#\s]*=)[^&#\s]+`)
)

// Capture returns a copy of c that is safe to save: secrets are hidden and the
// fingerprint is filled in. Call it just before InsertCapture.
//
// A body that isn't valid JSON can't be searched for secrets, so it is dropped
// (saved as NULL). A dropped response body adds the "omitted" warning flag.
func Capture(c store.Capture) store.Capture {
	c.QueryJSON = cleanObject(c.QueryJSON)
	c.ReqHeaders = cleanObject(c.ReqHeaders)
	c.ResHeaders = cleanObject(c.ResHeaders)

	c.ReqBody, _ = cleanBody(c.ReqBody)

	var ok bool
	c.ResBody, ok = cleanBody(c.ResBody)
	if !ok {
		if c.WarningFlags == "" {
			c.WarningFlags = "omitted"
		} else {
			c.WarningFlags += ",omitted"
		}
	}

	// This must come after the query is cleaned, so the hash never depends on
	// a secret.
	c.Fingerprint = Fingerprint(c.Method, c.Path, c.QueryJSON)
	return c
}

// JSON hides the secrets in a JSON document. Use it on live responses at replay
// time too, so both sides of the diff have been through the same rules.
//
// Empty secrets ("" and null) are left alone, so a token that goes missing or
// becomes empty still shows up as a difference.
func JSON(body []byte) ([]byte, error) {
	if len(body) == 0 {
		return body, nil
	}

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber() // keep big numbers exact instead of turning them into float64

	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse json: %w", err)
	}
	// Decode stops after the first value, so check that nothing follows it.
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("parse json: extra data after the first value")
	}

	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false) // keep & < > readable
	if err := enc.Encode(redact(doc, false)); err != nil {
		return nil, fmt.Errorf("write json: %w", err)
	}
	return bytes.TrimSpace(out.Bytes()), nil // Encode adds a newline
}

// Fingerprint returns the same SHA-256 hash for the same method, path and
// query. Pass a query that has already been cleaned.
func Fingerprint(method, path, queryJSON string) string {
	sum := sha256.Sum256([]byte(method + "\n" + path + "\n" + queryJSON))
	return hex.EncodeToString(sum[:])
}

// redact walks a decoded JSON value. secret is true once we are underneath a
// secret name, and then every string and number below it is hidden.
func redact(value any, secret bool) any {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			v[key] = redact(child, secret || secretName.MatchString(key))
		}
		return v

	case []any:
		for i, child := range v {
			v[i] = redact(child, secret)
		}
		return v

	case string:
		if secret && v != "" {
			return Redacted
		}
		return secretInURL.ReplaceAllString(v, "${1}"+Redacted)

	case json.Number:
		if secret {
			return Redacted
		}
		return v

	default: // true, false and null
		return v
	}
}

// cleanObject cleans a query or headers column. Those columns must always hold
// a JSON object, so anything unreadable becomes an empty one.
func cleanObject(s string) string {
	cleaned, err := JSON([]byte(s))
	if err != nil || len(cleaned) == 0 {
		return "{}"
	}
	return string(cleaned)
}

// cleanBody returns false if the body had to be dropped.
func cleanBody(body sql.NullString) (sql.NullString, bool) {
	if !body.Valid {
		return body, true
	}
	cleaned, err := JSON([]byte(body.String))
	if err != nil {
		return sql.NullString{}, false
	}
	return sql.NullString{String: string(cleaned), Valid: true}, true
}
