package session

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestOpenCodeClientRunCreatesRunsAndDisposes(t *testing.T) {
	workingDir := "/tmp/code workspace"
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)

		switch r.URL.Path {
		case "/session":
			if r.Method != http.MethodPost {
				t.Errorf("session method = %q, want POST", r.Method)
			}
			if got := r.URL.Query().Get("directory"); got != workingDir {
				t.Errorf("session directory = %q, want %q", got, workingDir)
			}
			var body struct {
				Title string `json:"title"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode session request: %v", err)
			} else if body.Title != "test session" {
				t.Errorf("session title = %q, want %q", body.Title, "test session")
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"session-123"}`)

		case "/session/session-123/command":
			if r.Method != http.MethodPost {
				t.Errorf("command method = %q, want POST", r.Method)
			}
			if got := r.URL.Query().Get("directory"); got != workingDir {
				t.Errorf("command directory = %q, want %q", got, workingDir)
			}
			var body CommandRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode command request: %v", err)
			} else if body.Command != "search" || !reflect.DeepEqual(body.Args, []string{"gateway"}) {
				t.Errorf("command request = %#v, want search [gateway]", body)
			}
			fmt.Fprint(w, `{"parts":[{"type":"text","text":"found code"}]}`)

		case "/instance/dispose":
			if r.Method != http.MethodPost {
				t.Errorf("dispose method = %q, want POST", r.Method)
			}
			if got := r.URL.Query().Get("directory"); got != workingDir {
				t.Errorf("dispose directory = %q, want %q", got, workingDir)
			}
			w.WriteHeader(http.StatusNoContent)

		default:
			t.Errorf("unexpected request path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewOpenCodeClient(server.URL, server.Client())
	got, err := client.Run(context.Background(), workingDir, "test session", CommandRequest{
		Command: "search",
		Args:    []string{"gateway"},
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	wantResult := `{"parts":[{"type":"text","text":"found code"}]}`
	if string(got) != wantResult {
		t.Errorf("Run result = %q, want %q", got, wantResult)
	}
	wantRequests := []string{
		"POST /session",
		"POST /session/session-123/command",
		"POST /instance/dispose",
	}
	if !reflect.DeepEqual(requests, wantRequests) {
		t.Errorf("request sequence = %#v, want %#v", requests, wantRequests)
	}
}

func TestOpenCodeClientRunDisposesAfterCommandFailure(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)

		switch r.URL.Path {
		case "/session":
			fmt.Fprint(w, `{"id":"session-123"}`)
		case "/session/session-123/command":
			http.Error(w, "upstream command failed", http.StatusInternalServerError)
		case "/instance/dispose":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewOpenCodeClient(server.URL, server.Client())
	_, err := client.Run(context.Background(), t.TempDir(), "failure test", CommandRequest{Command: "search"})
	if err == nil {
		t.Fatal("Run returned no error after command failure")
	}

	wantRequests := []string{"/session", "/session/session-123/command", "/instance/dispose"}
	if !reflect.DeepEqual(requests, wantRequests) {
		t.Errorf("request sequence after failure = %#v, want %#v", requests, wantRequests)
	}
}
