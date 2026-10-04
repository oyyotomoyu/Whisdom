package ai

import (
	"context"
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/whisdom/server/config"
)

func TestHashEmbedderEmbed(t *testing.T) {
	t.Parallel()
	e := NewHashEmbedder()
	out, err := e.Embed(context.Background(), []string{"refund policy", "refund policy", "", "vacation days"})
	if err != nil {
		t.Fatalf("Embed: %v", err)
	}
	if len(out) != 4 || len(out[0]) != hashEmbeddingDims {
		t.Fatalf("got %d vectors of len %d", len(out), len(out[0]))
	}
	if cosineSimilarity(out[0], out[1]) < 0.999 {
		t.Error("same text should embed identically")
	}
	if cosineSimilarity(out[0], out[3]) > 0.5 {
		t.Error("unrelated text should not be similar")
	}

	if out, err := e.Embed(context.Background(), nil); err != nil || len(out) != 0 {
		t.Errorf("nil input = %v, %v", out, err)
	}
	if _, err := e.Embed(canceledContext(), []string{"x"}); err == nil {
		t.Error("canceled context should return an error")
	}
}

func TestHashEmbed(t *testing.T) {
	t.Parallel()
	norm := func(v []float64) float64 {
		var s float64
		for _, x := range v {
			s += x * x
		}
		return math.Sqrt(s)
	}
	if n := norm(hashEmbed("Hello, World! hello")); math.Abs(n-1) > 1e-9 {
		t.Errorf("vector norm = %v, want 1", n)
	}
	if cosineSimilarity(hashEmbed("Refund!"), hashEmbed("refund")) < 0.999 {
		t.Error("case and punctuation should be ignored")
	}
	for _, empty := range []string{"", "   ", "a b c", "!!! ??"} {
		if n := norm(hashEmbed(empty)); n != 0 {
			t.Errorf("hashEmbed(%q) norm = %v, want zero vector", empty, n)
		}
	}
}

func TestNormalizeVector(t *testing.T) {
	t.Parallel()
	v := []float64{3, 4}
	normalizeVector(v)
	if math.Abs(v[0]-0.6) > 1e-9 || math.Abs(v[1]-0.8) > 1e-9 {
		t.Errorf("normalize = %v", v)
	}
	zero := []float64{0, 0}
	normalizeVector(zero)
	if zero[0] != 0 || zero[1] != 0 {
		t.Error("zero vector must stay zero (no NaN)")
	}
	assertNoPanic(t, "normalizeVector(nil)", func() { normalizeVector(nil) })
}

func TestCosineSimilarity(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		a, b []float64
		want float64
	}{
		{"identical", []float64{1, 2}, []float64{1, 2}, 1},
		{"orthogonal", []float64{1, 0}, []float64{0, 1}, 0},
		{"opposite", []float64{1, 0}, []float64{-1, 0}, -1},
		{"length mismatch", []float64{1}, []float64{1, 0}, 0},
		{"empty", nil, nil, 0},
		{"zero vector", []float64{0, 0}, []float64{1, 1}, 0},
	}
	for _, tc := range cases {
		if got := cosineSimilarity(tc.a, tc.b); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestNewOllamaEmbedderDefaults(t *testing.T) {
	t.Parallel()
	e := NewOllamaEmbedder(config.ModelConfig{})
	if e.runtimeURL != "http://127.0.0.1:11434" || e.model != "nomic-embed-text" || e.client == nil {
		t.Errorf("defaults = %+v", e)
	}
	e = NewOllamaEmbedder(config.ModelConfig{RuntimeURL: "http://host:1/", EmbeddingModel: "  custom  "})
	if e.runtimeURL != "http://host:1" || e.model != "custom" {
		t.Errorf("custom = %+v", e)
	}
}

func TestOllamaEmbedderSuccess(t *testing.T) {
	t.Parallel()
	srv := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		if r.URL.Path != "/api/embed" || r.Method != http.MethodPost || body["model"] != "m" {
			t.Errorf("unexpected request %s %s %v", r.Method, r.URL.Path, body)
		}
		w.Write([]byte(`{"embeddings":[[1,0],[0,1]]}`))
	})
	e := NewOllamaEmbedder(config.ModelConfig{RuntimeURL: srv.URL, EmbeddingModel: "m"})
	out, err := e.Embed(context.Background(), []string{"a", "b"})
	if err != nil || len(out) != 2 || out[1][1] != 1 {
		t.Errorf("Embed = %v, %v", out, err)
	}
}

func TestOllamaEmbedderErrors(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"error with message":    {500, `{"error":"model not found"}`, "model not found"},
		"error without message": {503, `{}`, "503"},
		"non-json error":        {502, `<html>bad gateway</html>`, "decode"},
		"invalid json":          {200, `{"embeddings":`, "decode"},
		"count mismatch":        {200, `{"embeddings":[[1]]}`, "1 vectors for 2 inputs"},
	}
	for name, tc := range cases {
		srv := stubServer(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
			w.WriteHeader(tc.status)
			w.Write([]byte(tc.body))
		})
		e := NewOllamaEmbedder(config.ModelConfig{RuntimeURL: srv.URL})
		_, err := e.Embed(context.Background(), []string{"a", "b"})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want containing %q", name, err, tc.want)
		}
	}
}

func TestOllamaEmbedderInputAndConnectionErrors(t *testing.T) {
	t.Parallel()
	never := stubServer(t, failIfCalled(t))
	e := NewOllamaEmbedder(config.ModelConfig{RuntimeURL: never.URL})
	if out, err := e.Embed(context.Background(), nil); out != nil || err != nil {
		t.Errorf("empty input = %v, %v; want nil, nil without a request", out, err)
	}
	if _, err := e.Embed(canceledContext(), []string{"x"}); err == nil {
		t.Error("canceled context should fail")
	}

	down := NewOllamaEmbedder(config.ModelConfig{RuntimeURL: unreachableURL(t)})
	if _, err := down.Embed(context.Background(), []string{"x"}); err == nil {
		t.Error("unreachable runtime should fail")
	}
	bad := NewOllamaEmbedder(config.ModelConfig{RuntimeURL: "http://bad host"})
	if _, err := bad.Embed(context.Background(), []string{"x"}); err == nil {
		t.Error("malformed runtime URL should fail")
	}
}
