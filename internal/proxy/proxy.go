package proxy 

import (
	"bytes"
	"net/http"
	"time"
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