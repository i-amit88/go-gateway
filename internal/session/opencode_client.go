package session

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type OpenCodeClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewOpenCodeClient(baseURL string, httpClient *http.Client) *OpenCodeClient {
	return &OpenCodeClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
	}
}

// Run creates an OpenCode session, runs a command in it, then disposes
// of the OpenCode instance associated with the working directory.
func (c *OpenCodeClient) Run(ctx context.Context,
	workingDir string,
	title string,
	request CommandRequest) ([]byte, error) {

	sessionID, err := c.createSession(ctx, workingDir, title)
	if err != nil {
		return nil, err
	}

	commandResult, commandErr := c.runCommand(
		ctx,
		workingDir,
		sessionID,
		request,
	)

	cleanupContext, cancelCleanup := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancelCleanup()
	_, disposeErr := c.disposeInstance(cleanupContext, workingDir)

	if commandErr != nil {
		return nil, commandErr
	}
	if disposeErr != nil {
		return nil, disposeErr
	}

	return commandResult, nil
}

func (c *OpenCodeClient) createSession(
	ctx context.Context,
	workingDir string,
	title string) (string, error) {
	// created josn for title with also a vlue
	requestBody, err := json.Marshal(struct {
		Title string `json:"title"`
	}{
		Title: title,
	})

	if err != nil {
		return "", fmt.Errorf("encode OpenCode session request: %w", err)

	}

	endpoint := c.baseURL + "/session?directory=" +
		url.QueryEscape(workingDir)

	responseBody, statusCode, err := c.send(
		ctx,
		http.MethodPost,
		endpoint,
		requestBody,
	)
	if err != nil {
		return "", fmt.Errorf("create OpenCode session: %w", err)
	}
	if statusCode < http.StatusOK || statusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("create OpenCode session: upstream returned HTTP %d", statusCode)
	}

	var response struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(responseBody, &response); err != nil {
		return "", fmt.Errorf("decode OpenCode session response: %w", err)
	}
	if response.ID == "" {
		return "", fmt.Errorf("OpenCode session response has no id")
	}

	return response.ID, nil

}

func (c *OpenCodeClient) runCommand(
	ctx context.Context,
	workingDir string,
	sessionID string,
	command CommandRequest,
) ([]byte, error) {
	requestBody, err := json.Marshal(command)
	if err != nil {
		return nil, fmt.Errorf("encode OpenCode command request: %w", err)
	}

	endpoint := c.baseURL + "/session/" +
		url.PathEscape(sessionID) +
		"/command?directory=" + url.QueryEscape(workingDir)

	responseBody, statusCode, err := c.send(
		ctx,
		http.MethodPost,
		endpoint,
		requestBody,
	)
	if err != nil {
		return nil, fmt.Errorf("run OpenCode command: %w", err)
	}
	if statusCode < http.StatusOK || statusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("run OpenCode command: upstream returned HTTP %d", statusCode)
	}

	return responseBody, nil
}

func (c *OpenCodeClient) disposeInstance(
	ctx context.Context,
	workingDir string,
) ([]byte, error) {
	endpoint := c.baseURL + "/instance/dispose?directory=" +
		url.QueryEscape(workingDir)

	responseBody, statusCode, err := c.send(
		ctx,
		http.MethodPost,
		endpoint,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("dispose OpenCode instance: %w", err)
	}
	if statusCode < http.StatusOK || statusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("dispose OpenCode instance: upstream returned HTTP %d", statusCode)
	}

	return responseBody, nil
}

func (c *OpenCodeClient) send(
	ctx context.Context,
	method string,
	endpoint string,
	requestBody []byte,
) ([]byte, int, error) {
	var body io.Reader
	if requestBody != nil {
		body = bytes.NewReader(requestBody)
	}

	request, err := http.NewRequestWithContext(
		ctx,
		method,
		endpoint,
		body,
	)
	if err != nil {
		return nil, 0, err
	}

	if requestBody != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, response.StatusCode, err
	}

	return responseBody, response.StatusCode, nil
}
