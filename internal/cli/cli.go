// Package cli holds the commands that run once and exit: pin and test.
package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/stevenrodriguez/rewind/internal/store"
)

// Exit codes. CI can tell "your API changed" (1) from "Rewind couldn't run" (2).
const (
	exitOK         = 0
	exitRegression = 1
	exitError      = 2
)

// openStore opens the same database that `rewind start` uses.
func openStore() (*store.Store, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find home folder: %w", err)
	}
	return store.Open(filepath.Join(homeDir, ".rewind", "rewind.db"))
}

// requestName describes a request, such as "GET /api/products?cat=books".
func requestName(method, path, queryJSON string) string {
	name := method + " " + path

	var query url.Values
	if err := json.Unmarshal([]byte(queryJSON), &query); err != nil || len(query) == 0 {
		return name
	}
	// Encode turns [REDACTED] into %5BREDACTED%5D, so undo that for reading.
	text, err := url.QueryUnescape(query.Encode())
	if err != nil {
		return name
	}
	return name + "?" + text
}
