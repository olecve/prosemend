// Package client calls a running proofbridge server. The CLI's fix and
// polish commands and the TUI's try-it box use it.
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

	"github.com/olecve/proofbridge/internal/engine"
	"github.com/olecve/proofbridge/internal/server"
)

// DefaultURL is where the server listens unless -port says otherwise.
const DefaultURL = "http://127.0.0.1:8090"

// noRedirects never follows a redirect, so the user's text cannot be sent
// on to another address.
var noRedirects = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Correct sends text to baseURL's /fix or /polish route.
func Correct(ctx context.Context, baseURL string, mode engine.Mode, text string) (server.Response, error) {
	body, err := json.Marshal(server.Request{Text: text})
	if err != nil {
		return server.Response{}, err
	}
	url := strings.TrimRight(baseURL, "/") + "/" + string(mode)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return server.Response{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := noRedirects.Do(req)
	if err != nil {
		return server.Response{}, fmt.Errorf("proofbridge is not running at %s? %w", baseURL, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return server.Response{}, err
	}
	if resp.StatusCode != http.StatusOK {
		var e server.ErrorResponse
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			return server.Response{}, fmt.Errorf("proofbridge: %s", e.Error)
		}
		return server.Response{}, fmt.Errorf("proofbridge: HTTP %d", resp.StatusCode)
	}
	var out server.Response
	if err := json.Unmarshal(raw, &out); err != nil {
		return server.Response{}, fmt.Errorf("proofbridge: unexpected answer: %w", err)
	}
	if out.Text == "" {
		return server.Response{}, errors.New("proofbridge: empty answer")
	}
	return out, nil
}
