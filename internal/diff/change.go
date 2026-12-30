// Package diff compares two JSON documents.
//
// Only the Change type exists so far, because `rewind test` prints and saves
// changes. The comparison itself is still to be written.
package diff

// The kinds of change.
const (
	Removed = "removed" // in the baseline, missing from the live response
	Added   = "added"   // in the live response, missing from the baseline
	Changed = "changed" // in both, with different values
)

// Change is one difference between the baseline and the live response.
type Change struct {
	Kind string `json:"kind"`
	Path string `json:"path"` // such as $.items[0].price
	Old  string `json:"old"`  // baseline value as JSON text, empty when Added
	New  string `json:"new"`  // live value as JSON text, empty when Removed
}
