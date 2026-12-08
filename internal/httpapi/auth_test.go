package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWithAPIKeyRejectsAnEmptyConfiguredSecret(t *testing.T) {
	called := false
	handler := WithAPIKey("", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || called {
		t.Fatalf("empty configured key produced status=%d called=%t, want 401 and no handler call", response.Code, called)
	}
}
