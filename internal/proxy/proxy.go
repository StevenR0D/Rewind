package proxy

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/stevenrodriguez/rewind/internal/queue"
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
	queue := queue.NewQueue(256)
	go queue.BatchWriter(s)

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

		var err error
		var UUID uuid.UUID
		UUID, err = uuid.NewV7() // quick unique ID
		if err != nil {
			log.Printf("error generating unique ID: %v", err)
			return
		}
		capture.ID = UUID.String()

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

		if ok := queue.Enqueue(capture); !ok {
			log.Printf("failed to enqueue capture: %v", capture.ID)
		}

		log.Printf("%s %s status=%d ttfb=%v duration=%v bytes=%d truncated=%v",
			r.Method,
			r.URL.Path,
			cw.statusCode,
			cw.ttfb,
			duration,
			cw.buf.Len(),
			cw.truncated,
		)
	}), nil
}
