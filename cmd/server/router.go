package main

import (
	"net/http"
	"sync/atomic"
	"time"
)

var startedAt = time.Now()
var requestCount uint64
var wsConnections int64
var signalHub = newSignalingHub()

func newRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", withMetrics(indexHandler))
	mux.HandleFunc("/healthz", withMetrics(healthHandler))
	mux.HandleFunc("/api/hello", withMetrics(helloHandler))
	mux.HandleFunc("/api/items", withMetrics(itemsHandler))
	mux.HandleFunc("/api/slow", withMetrics(slowHandler))
	mux.HandleFunc("/metrics", withMetrics(metricsHandler))
	mux.HandleFunc("/ws", wsHandler)
	mux.HandleFunc("/signal", signalHandler)
	return mux
}

func withMetrics(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		atomic.AddUint64(&requestCount, 1)
		next(w, r)
	}
}
