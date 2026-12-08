package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"
)

func helloHandler(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("hello from upstream\n"))
}
func echoHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Method   string              `json:"method"`
		Path     string              `json:"path"`
		Query    map[string][]string `json:"query"`
		RawQuery string              `json:"raw_query"`
	}{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), RawQuery: r.URL.RawQuery})
}

func slowHandler(w http.ResponseWriter, r *http.Request) {
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()

	select {
	case <-timer.C:
		fmt.Fprintln(w, "slow response from upstream")
	case <-r.Context().Done():
		log.Printf("slow request cancelled: %v", r.Context().Err())
	}
}
func healthHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "OK")
}

func newMux() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/hello", helloHandler)
	mux.HandleFunc("/echo", echoHandler)
	mux.HandleFunc("/slow", slowHandler)
	mux.HandleFunc("/health", healthHandler)
	return mux
}

func main() {
	log.Println("upstream starting on :9090")
	if err := http.ListenAndServe(":9090", newMux()); err != nil {
		log.Fatalf("error starting server for upstream: %v", err)
	}
}
