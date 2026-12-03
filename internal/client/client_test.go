package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/olecve/proofbridge/internal/engine"
	"github.com/olecve/proofbridge/internal/server"
)

func TestCorrect(t *testing.T) {
	ts := httptest.NewServer((&server.Server{Engine: engine.Fake{}}).Handler())
	defer ts.Close()

	out, err := Correct(context.Background(), ts.URL, engine.ModeFix, "teh end\n")
	if err != nil {
		t.Fatal(err)
	}
	if out.Text != "the end\n" || !out.Changed {
		t.Errorf("got %+v", out)
	}

	_, err = Correct(context.Background(), ts.URL, engine.ModeFix, " ")
	if err == nil || !strings.Contains(err.Error(), "text is empty") {
		t.Errorf("empty text: err = %v", err)
	}
}

func TestCorrectNotRunning(t *testing.T) {
	_, err := Correct(context.Background(), "http://127.0.0.1:1", engine.ModeFix, "x")
	if err == nil || !strings.Contains(err.Error(), "not running") {
		t.Errorf("err = %v", err)
	}
}

func TestCorrectRefusesRedirects(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the text was sent on to %s", r.URL)
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/fix", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	if _, err := Correct(context.Background(), srv.URL, engine.ModeFix, "secret text"); err == nil {
		t.Error("a redirect answer was accepted")
	}
}
