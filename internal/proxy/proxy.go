package proxy 

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)
)

  const maxCapturedBytes = 32 * 1024

  type captureWriter struct{
	http.ResponseWriter
	statusCode int
	start_time time.Time
	ttfb time.Duration
	headerFlag bool
	buf bytes.Buffer
	truncated bool 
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
	remaining := maxCapturedBytes - w.buf.Len()
	if remaining>0 {
		if len(b) <= remaining{
			w.buf.Write(b)
		}else{
			w.buf.Write(b[:remaining])
			w.truncated = true
		}
	}else if (len(b)>0){
		w.truncated = true
	}

	return w.ResponseWriter.Write(b)

  }
  
  func New(targetURL string) (http.Handler, error){
	target, err := url.Parse(targetURL)

	if err != nil {
		return nil, err
	}
	rp := httputil.NewSingleHostReverseProxy(target)

	originalDirector := rp.director
	rp.director = func(req *http.Request){
		originalDirector(req)
		req.Header.Del("Accept-Encoding")
	}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cw := &captureWriter{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
			start_time:     time.Now(),
		}

		rp.ServeHTTP(cw, r)

		duration := time.Since(cw.start_time)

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