package jobs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerSubmitAndGet(t *testing.T) {
	manager := newTestManager(t)
	worker := NewWorker(manager, &recordingExecutor{}, 2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go worker.Run(ctx)
	handler := NewHandler(manager, worker)
	workspace := t.TempDir()

	submitRequest := httptest.NewRequest(http.MethodPost, "/jobs", strings.NewReader(
		`{"directory":"`+workspace+`","command":"echo","args":["hello"]}`,
	))
	submitResponse := httptest.NewRecorder()
	handler.Submit(submitResponse, submitRequest)

	if submitResponse.Code != http.StatusAccepted {
		t.Fatalf("POST status = %d, want %d, body=%q", submitResponse.Code, http.StatusAccepted, submitResponse.Body.String())
	}
	var submitted Job
	if err := json.Unmarshal(submitResponse.Body.Bytes(), &submitted); err != nil {
		t.Fatalf("decode submit response: %v", err)
	}
	if submitted.ID == "" || submitted.Status != StatusQueued {
		t.Fatalf("unexpected submit response: %#v", submitted)
	}

	waitForStatus(t, manager, submitted.ID, StatusSucceeded)
	getRequest := httptest.NewRequest(http.MethodGet, "/jobs/"+submitted.ID, nil)
	getRequest.SetPathValue("id", submitted.ID)
	getResponse := httptest.NewRecorder()
	handler.Get(getResponse, getRequest)
	if getResponse.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200", getResponse.Code)
	}
	var fetched Job
	if err := json.Unmarshal(getResponse.Body.Bytes(), &fetched); err != nil {
		t.Fatalf("decode get response: %v", err)
	}
	if fetched.ID != submitted.ID || fetched.Status != StatusSucceeded || fetched.Directory != workspace {
		t.Fatalf("GET response = %#v, does not match submitted job %#v", fetched, submitted)
	}
}

func TestHandlerSubmitRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "invalid JSON", body: "{"},
		{name: "missing directory", body: `{"command":"echo"}`},
		{name: "missing command", body: `{"directory":"/tmp"}`},
		{name: "directory does not exist", body: `{"directory":"/path/that/does/not/exist","command":"echo"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := newTestManager(t)
			handler := NewHandler(manager, NewWorker(manager, &recordingExecutor{}, 1))
			request := httptest.NewRequest(http.MethodPost, "/jobs", strings.NewReader(test.body))
			response := httptest.NewRecorder()
			handler.Submit(response, request)
			if response.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", response.Code)
			}
		})
	}
}

func TestHandlerSubmitRejectsDirectoryOutsideConfiguredWorkspace(t *testing.T) {
	workspace := t.TempDir()
	manager, err := NewManager(nil, workspace)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(manager, NewWorker(manager, &recordingExecutor{}, 1), workspace)
	request := httptest.NewRequest(http.MethodPost, "/jobs", strings.NewReader(
		`{"directory":"`+t.TempDir()+`","command":"echo","args":["hello"]}`,
	))
	response := httptest.NewRecorder()
	handler.Submit(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("submit status = %d, want 400", response.Code)
	}
}

func TestHandlerSubmitReturnsRetryAfterWhenQueueIsFull(t *testing.T) {
	manager := newTestManager(t)
	worker := NewWorker(manager, &recordingExecutor{}, 1)
	if err := worker.Enqueue("already queued"); err != nil {
		t.Fatalf("fill queue: %v", err)
	}
	handler := NewHandler(manager, worker)
	workspace := t.TempDir()
	request := httptest.NewRequest(http.MethodPost, "/jobs", strings.NewReader(
		`{"directory":"`+workspace+`","command":"echo","args":["hello"]}`,
	))
	response := httptest.NewRecorder()
	handler.Submit(response, request)

	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("POST status = %d, want 429", response.Code)
	}
	if got := response.Header().Get("Retry-After"); got != "1" {
		t.Fatalf("Retry-After = %q, want 1", got)
	}
}

func TestHandlerIdempotentRetryDoesNotEnqueueAgain(t *testing.T) {
	manager := newTestManager(t)
	worker := NewWorker(manager, &recordingExecutor{}, 1)
	handler := NewHandler(manager, worker)
	workspace := t.TempDir()

	submit := func() *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/jobs", strings.NewReader(
			`{"directory":"`+workspace+`","command":"echo","args":["hello"]}`,
		))
		request.Header.Set("Idempotency-Key", "same-request")
		response := httptest.NewRecorder()
		handler.Submit(response, request)
		return response
	}

	first := submit()
	if first.Code != http.StatusAccepted {
		t.Fatalf("first POST status = %d, want 202", first.Code)
	}
	var firstJob Job
	if err := json.Unmarshal(first.Body.Bytes(), &firstJob); err != nil {
		t.Fatal(err)
	}

	// The first request occupied the only queue slot. A retry must return its
	// original job without trying to enqueue it again.
	second := submit()
	if second.Code != http.StatusAccepted {
		t.Fatalf("retry POST status = %d, want 202, body=%q", second.Code, second.Body.String())
	}
	var secondJob Job
	if err := json.Unmarshal(second.Body.Bytes(), &secondJob); err != nil {
		t.Fatal(err)
	}
	if secondJob.ID != firstJob.ID {
		t.Fatalf("retry job ID = %q, want %q", secondJob.ID, firstJob.ID)
	}
}

func TestHandlerGetUnknownJobReturnsNotFound(t *testing.T) {
	manager := newTestManager(t)
	handler := NewHandler(manager, NewWorker(manager, &recordingExecutor{}, 1))
	request := httptest.NewRequest(http.MethodGet, "/jobs/missing", nil)
	request.SetPathValue("id", "missing")
	response := httptest.NewRecorder()
	handler.Get(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.Code)
	}
}
