// Package client calls a running prosemend server. The CLI's mode
// commands and the TUI's try-it box use it.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
)

// DefaultURL is where the server listens unless -port says otherwise.
const DefaultURL = "http://127.0.0.1:8090"

// noRedirects never follows a redirect, so the user's text cannot be sent
// on to another address.
var noRedirects = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Correct sends text to baseURL's route for mode.
func Correct(ctx context.Context, baseURL string, mode engine.Mode, text string) (server.Response, error) {
	var out server.Response
	if err := post(ctx, baseURL, string(mode), server.Request{Text: text}, &out); err != nil {
		return server.Response{}, err
	}
	if out.Text == "" {
		return server.Response{}, errors.New("prosemend: empty answer")
	}
	return out, nil
}

// Explain asks why each change from text to corrected was made.
func Explain(ctx context.Context, baseURL, text, corrected string) (string, error) {
	var out server.ExplainResponse
	if err := post(ctx, baseURL, "explain", server.ExplainRequest{Text: text, Corrected: corrected}, &out); err != nil {
		return "", err
	}
	if out.Text == "" {
		return "", errors.New("prosemend: empty answer")
	}
	return out.Text, nil
}

// post sends in as JSON to baseURL's route and reads the answer into out.
// Errors from the server start with "prosemend: ".
func post(ctx context.Context, baseURL, route string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	url := strings.TrimRight(baseURL, "/") + "/" + route
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := noRedirects.Do(req)
	if err != nil {
		return fmt.Errorf("prosemend is not running at %s? %w", baseURL, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var e server.ErrorResponse
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			return fmt.Errorf("prosemend: %s", e.Error)
		}
		return fmt.Errorf("prosemend: HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("prosemend: unexpected answer: %w", err)
	}
	return nil
}
