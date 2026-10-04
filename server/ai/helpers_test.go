package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// fakeEmbedder returns preset vectors (or an error) and records its inputs.
type fakeEmbedder struct {
	vectors [][]float64
	err     error

	mu    sync.Mutex
	calls [][]string
}

func (e *fakeEmbedder) Embed(ctx context.Context, texts []string) ([][]float64, error) {
	e.mu.Lock()
	e.calls = append(e.calls, texts)
	e.mu.Unlock()
	if e.err != nil {
		return nil, e.err
	}
	if e.vectors != nil {
		return e.vectors, nil
	}
	return NewHashEmbedder().Embed(ctx, texts)
}

// stubServer starts an httptest server for one test. handler receives the
// decoded JSON request body (nil for GET). It is closed automatically.
func stubServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, body map[string]any)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if r.Body != nil {
			raw, _ := io.ReadAll(r.Body)
			if len(raw) > 0 {
				_ = json.Unmarshal(raw, &body)
			}
		}
		handler(w, r, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// unreachableURL returns the URL of a server that has already been shut
// down, so connecting to it fails immediately.
func unreachableURL(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	return url
}

func canceledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func assertNoPanic(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s panicked: %v", name, r)
		}
	}()
	fn()
}

// failIfCalled is a server handler for paths that must never hit the network.
func failIfCalled(t *testing.T) func(http.ResponseWriter, *http.Request, map[string]any) {
	return func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
		t.Errorf("unexpected request to %s", r.URL.Path)
	}
}
