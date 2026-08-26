package httpapi

import (
	"log"
	"net/http"
	"time"
)

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("HTTP 处理异常: %v", recovered)
				writeAPIError(sw, 500, "internal_error", "服务内部错误", "")
			}
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, sw.status, time.Since(started).Round(time.Millisecond))
		}()
		next.ServeHTTP(sw, r)
	})
}
