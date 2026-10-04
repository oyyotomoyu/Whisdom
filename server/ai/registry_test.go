package ai

import (
	"context"
	"net/http"
	"sync"
	"testing"
)

// namedModel answers with its own name so tests can see which model ran.
type namedModel struct{ name string }

func (m namedModel) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	return GenerateResponse{Answer: m.name}, nil
}

func (m namedModel) Summarize(ctx context.Context, content string) (string, error) {
	return m.name, nil
}

func TestSwitchableModelDispatchesAndSwitches(t *testing.T) {
	t.Parallel()
	sw := NewSwitchableModel(namedModel{"first"})
	if r, _ := sw.Generate(context.Background(), GenerateRequest{}); r.Answer != "first" {
		t.Errorf("Generate went to %q", r.Answer)
	}
	sw.Set(namedModel{"second"})
	if s, _ := sw.Summarize(context.Background(), "x"); s != "second" {
		t.Errorf("Summarize went to %q after Set", s)
	}
}

func TestSwitchableModelConcurrentSet(t *testing.T) {
	t.Parallel()
	sw := NewSwitchableModel(namedModel{"a"})
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); sw.Set(namedModel{"b"}) }()
		go func() { defer wg.Done(); sw.Generate(context.Background(), GenerateRequest{}) }()
	}
	wg.Wait()
}

func TestSwitchableModelWithNilTarget(t *testing.T) {
	t.Parallel()
	for name, sw := range map[string]*SwitchableModel{
		"constructed with nil": NewSwitchableModel(nil),
		"set to nil":           func() *SwitchableModel { s := NewSwitchableModel(namedModel{"x"}); s.Set(nil); return s }(),
	} {
		assertNoPanic(t, name, func() {
			if _, err := sw.Generate(context.Background(), GenerateRequest{}); err == nil {
				t.Errorf("%s: Generate should return an error", name)
			}
			if _, err := sw.Summarize(context.Background(), "x"); err == nil {
				t.Errorf("%s: Summarize should return an error", name)
			}
		})
	}
}

func TestListOllamaModels(t *testing.T) {
	t.Parallel()
	srv := stubServer(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
		if r.URL.Path != "/api/tags" || r.Method != http.MethodGet {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Write([]byte(`{"models":[{"name":"gemma4"},{"name":"llama3"}]}`))
	})
	names, err := ListOllamaModels(context.Background(), srv.URL+"/")
	if err != nil || len(names) != 2 || names[0] != "gemma4" || names[1] != "llama3" {
		t.Errorf("ListOllamaModels = %v, %v", names, err)
	}
}

func TestListOllamaModelsErrors(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"http error":   {500, `{}`},
		"invalid json": {200, `not json`},
	} {
		srv := stubServer(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
			w.WriteHeader(tc.status)
			w.Write([]byte(tc.body))
		})
		if _, err := ListOllamaModels(context.Background(), srv.URL); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}

	empty := stubServer(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) { w.Write([]byte(`{}`)) })
	if names, err := ListOllamaModels(context.Background(), empty.URL); err != nil || len(names) != 0 {
		t.Errorf("no models = %v, %v", names, err)
	}

	if _, err := ListOllamaModels(context.Background(), unreachableURL(t)); err == nil {
		t.Error("unreachable runtime should fail")
	}
	if _, err := ListOllamaModels(context.Background(), "http://bad host"); err == nil {
		t.Error("malformed URL should fail")
	}
	// An empty URL falls back to the default local runtime; a canceled context
	// guarantees no real connection is attempted.
	if _, err := ListOllamaModels(canceledContext(), ""); err == nil {
		t.Error("canceled context should fail")
	}
}
