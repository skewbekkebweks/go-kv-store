package httpapi

import (
	"context"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"time"
)

type ctxKey string

const (
	requestIDHeader string = "X-Request-ID"
	requestIDCtxKey ctxKey = "requestID"
)

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (w *responseWriter) WriteHeader(statusCode int) {
	if w.statusCode != 0 {
		return
	}
	w.statusCode = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *responseWriter) Write(data []byte) (int, error) {
	if w.statusCode == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func loggingMiddleware(next http.Handler, metrics *metrics) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		wrapped := &responseWriter{
			ResponseWriter: w,
		}
		next.ServeHTTP(wrapped, r)

		metrics.requestsTotal.Add(1)

		statusCode := wrapped.statusCode
		if statusCode == 0 {
			statusCode = http.StatusOK
		}
		if 400 <= statusCode && statusCode < 500 {
			metrics.userErrorsTotal.Add(1)
		} else if 500 <= statusCode && statusCode < 600 {
			metrics.serverErrorsTotal.Add(1)
		}
		requestID, _ := r.Context().Value(requestIDCtxKey).(string)
		log.Printf(
			"method=%s path=%s status=%d duration=%s request_id=%s",
			r.Method, r.URL.Path, statusCode, time.Since(start), requestID,
		)
	})
}

func requestIDMiddleware(next http.Handler) http.Handler {
	var requestID atomic.Uint64
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		curRequestID := requestID.Add(1)

		curRequestIDStr := strconv.FormatUint(curRequestID, 10)
		ctx := context.WithValue(r.Context(), requestIDCtxKey, curRequestIDStr)

		w.Header().Set(requestIDHeader, curRequestIDStr)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if panicValue := recover(); panicValue != nil {
				log.Printf("panic: %v, stack: %s", panicValue, debug.Stack())

				if err := writeError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "server error"); err != nil {
					log.Printf("write error response: %v", err)
				}
			}
		}()

		next.ServeHTTP(w, r)
	})
}
