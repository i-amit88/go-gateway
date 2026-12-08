package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEchoRouteReturnsPathAndQuery(t *testing.T) {
	server := httptest.NewServer(newMux())
	defer server.Close()

	response, err := server.Client().Get(server.URL + "/echo?repo=go-gateway&tag=stage1&tag=verify")
	if err != nil {
		t.Fatalf("GET /echo: %v", err)
	}
	defer response.Body.Close()

	var got struct {
		Method   string              `json:"method"`
		Path     string              `json:"path"`
		Query    map[string][]string `json:"query"`
		RawQuery string              `json:"raw_query"`
	}
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode echo response: %v", err)
	}
	if got.Path != "/echo" || got.Query["repo"][0] != "go-gateway" || len(got.Query["tag"]) != 2 {
		t.Fatalf("echo response = %#v, want path and all query values", got)
	}
}

func TestHealthRouteIsRegisteredOnServingMux(t *testing.T) {
	response := httptest.NewRecorder()
	newMux().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if response.Code != http.StatusOK || response.Body.String() != "OK\n" {
		t.Fatalf("health response = %d %q, want 200 OK", response.Code, response.Body.String())
	}
}
