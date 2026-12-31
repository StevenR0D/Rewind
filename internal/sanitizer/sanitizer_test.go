package sanitizer

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/stevenrodriguez/rewind/internal/store"
)

func TestJSON(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain field is kept", `{"name":"book"}`, `{"name":"book"}`},
		{"secret is hidden", `{"password":"hunter2"}`, `{"password":"[REDACTED]"}`},
		{"name can contain the word", `{"accessToken":"abc"}`, `{"accessToken":"[REDACTED]"}`},
		{"case is ignored", `{"X-API-Key":"abc"}`, `{"X-API-Key":"[REDACTED]"}`},
		{"secret number is hidden", `{"token":12345}`, `{"token":"[REDACTED]"}`},
		{"nested secret is hidden", `{"a":[{"secret":"abc"}]}`, `{"a":[{"secret":"[REDACTED]"}]}`},
		{"everything under a secret is hidden", `{"token":{"value":"abc"}}`, `{"token":{"value":"[REDACTED]"}}`},
		{"empty secret is kept", `{"token":""}`, `{"token":""}`},
		{"null secret is kept", `{"token":null}`, `{"token":null}`},
		{"secret in a link is hidden", `{"next":"/items?page=2&api_key=abc"}`, `{"next":"/items?page=2&api_key=[REDACTED]"}`},
		{"big number stays exact", `{"id":12345678901234567890}`, `{"id":12345678901234567890}`},
		{"cleaning twice changes nothing", `{"token":"[REDACTED]"}`, `{"token":"[REDACTED]"}`},
		{"empty body", ``, ``},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := JSON([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestJSONRejectsOtherText(t *testing.T) {
	for _, in := range []string{`<html>`, `password=hunter2`, `{"a":1} extra`, `{"a":`} {
		if _, err := JSON([]byte(in)); err == nil {
			t.Errorf("JSON(%q) should have failed", in)
		}
	}
}

func TestCaptureHidesSecretsEverywhere(t *testing.T) {
	got := Capture(store.Capture{
		Method:     "GET",
		Path:       "/api/products",
		QueryJSON:  `{"api_key":["hunter2"],"cat":["books"]}`,
		ReqHeaders: `{"Authorization":["Bearer hunter2"],"Referer":["http://x/?token=hunter2"]}`,
		ResHeaders: `{"Set-Cookie":["id=hunter2"]}`,
		ReqBody:    sql.NullString{String: `password=hunter2`, Valid: true},
		ResBody:    sql.NullString{String: `{"token":"hunter2"}`, Valid: true},
	})

	saved := got.QueryJSON + got.ReqHeaders + got.ResHeaders + got.ReqBody.String + got.ResBody.String
	if strings.Contains(saved, "hunter2") {
		t.Errorf("secret survived: %s", saved)
	}
	// The value stays a list, so the query can still be rebuilt at replay time.
	if want := `{"api_key":["[REDACTED]"],"cat":["books"]}`; got.QueryJSON != want {
		t.Errorf("query = %s, want %s", got.QueryJSON, want)
	}
	if got.WarningFlags != "" {
		t.Errorf("flags = %q, want none", got.WarningFlags)
	}
}

func TestCaptureDropsBodyThatIsNotJSON(t *testing.T) {
	got := Capture(store.Capture{
		ResBody: sql.NullString{String: `<html>hunter2</html>`, Valid: true},
	})
	if got.ResBody.Valid {
		t.Error("body should have been dropped")
	}
	if got.WarningFlags != "omitted" {
		t.Errorf("flags = %q, want omitted", got.WarningFlags)
	}
}

func TestFingerprint(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		query  string
		want   string
	}{
		{"no query", "GET", "/api/products", `{}`, "GET /api/products"},
		{"value is left out", "GET", "/api/products", `{"category":["books"]}`, "GET /api/products?category"},
		{"names are sorted", "GET", "/api/products", `{"page":["2"],"category":["books"]}`, "GET /api/products?category&page"},
		{"repeated parameter is listed once", "GET", "/api/products", `{"tag":["a","b"]}`, "GET /api/products?tag"},
		{"different path", "GET", "/api/orders", `{"category":["books"]}`, "GET /api/orders?category"},
		{"different method", "HEAD", "/api/products", `{"category":["books"]}`, "HEAD /api/products?category"},
		{"unreadable query", "GET", "/api/products", `{"category":`, "GET /api/products"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Fingerprint(tt.method, tt.path, tt.query); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("books and shoes match", func(t *testing.T) {
		books := Fingerprint("GET", "/api/products", `{"category":["books"]}`)
		shoes := Fingerprint("GET", "/api/products", `{"category":["shoes"]}`)
		if books != shoes {
			t.Errorf("%q and %q should be the same", books, shoes)
		}
	})

	t.Run("secret value never appears", func(t *testing.T) {
		query := `{"api_key":["hunter2"]}`
		want := "GET /api/products?api_key"

		// Check the raw query too, not only one that Capture has cleaned.
		if got := Fingerprint("GET", "/api/products", query); got != want {
			t.Errorf("raw query: got %q, want %q", got, want)
		}
		c := Capture(store.Capture{Method: "GET", Path: "/api/products", QueryJSON: query})
		if c.Fingerprint != want {
			t.Errorf("through Capture: got %q, want %q", c.Fingerprint, want)
		}
	})
}
