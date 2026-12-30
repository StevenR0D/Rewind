package proxy

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/stevenrodriguez/rewind/internal/store"
)

const defaultMaxCapturedBytes = 32 * 1024

type captureWriter struct {
	http.ResponseWriter
	maxCapturedBytes int
	statusCode       int
	start_time       time.Time
	ttfb             time.Duration
	headerFlag       bool
	buf              bytes.Buffer
	truncated        bool
}

func (w *captureWriter) WriteHeader(code int) {
	if !w.headerFlag {
		w.statusCode = code
		w.ttfb = time.Since(w.start_time)
		w.headerFlag = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *captureWriter) Write(b []byte) (int, error) {

	if !w.headerFlag {
		w.WriteHeader(http.StatusOK)
	}
	remaining := w.maxCapturedBytes - w.buf.Len()
	if remaining > 0 {
		if len(b) <= remaining {
			w.buf.Write(b)
		} else {
			w.buf.Write(b[:remaining])
			w.truncated = true
		}
	} else if len(b) > 0 {
		w.truncated = true
	}

	return w.ResponseWriter.Write(b)

}

func New(targetURL string, maxBytes int, s *store.Store) (http.Handler, error) {
	target, err := url.Parse(targetURL)

	if err != nil {
		return nil, err
	}
	rp := httputil.NewSingleHostReverseProxy(target)

	originalDirector := rp.Director
	rp.Director = func(req *http.Request) {
		originalDirector(req)
		req.Header.Del("Accept-Encoding")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if maxBytes <= 0 {
			maxBytes = defaultMaxCapturedBytes
		}
		cw := &captureWriter{
			ResponseWriter:   w,
			statusCode:       http.StatusOK,
			start_time:       time.Now(),
			maxCapturedBytes: maxBytes,
		}

		rp.ServeHTTP(cw, r)

		duration := time.Since(cw.start_time)

		capture := store.Capture{
			ID:          fmt.Sprintf("%d", time.Now().UnixNano()), // quick unique ID for Week 1
			StartedAt:   cw.start_time.UnixMilli(),
			Method:      r.Method,
			Path:        r.URL.Path,
			Status_Code: cw.statusCode,
			TTFBMs:      cw.ttfb.Milliseconds(),
			DurationMs:  duration.Milliseconds(),
			ReqHeaders:  "{}",
			ResHeaders:  "{}",
			ReqBody:     sql.NullString{Valid: false},
			ResBody:     sql.NullString{String: cw.buf.String(), Valid: cw.buf.Len() > 0},
			Fingerprint: "",
		}

		queryJSON := "{}"
		q := r.URL.Query()
		if len(q) > 0 {
			b, err := json.Marshal(q)
			if err == nil {
				queryJSON = string(b)
			}
		}
		capture.QueryJSON = queryJSON

		if cw.truncated {
			capture.WarningFlags = "truncated"
			capture.ResBody = sql.NullString{String: "", Valid: false}
		}

		if err := s.InsertCapture(capture); err != nil {
			log.Printf("insert capture error: %v", err)
		}

		log.Printf("%s %s?%s status=%d ttfb=%v duration=%v bytes=%d truncated=%v",
			r.Method,
			r.URL.Path,
			r.URL.RawQuery,
			cw.statusCode,
			cw.ttfb,
			duration,
			cw.buf.Len(),
			cw.truncated,
		)
	}), nil
}
