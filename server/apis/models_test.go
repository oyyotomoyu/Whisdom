package apis

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/whisdom/server/ai"
	"github.com/whisdom/server/config"
	"github.com/whisdom/server/system"
)

func ollamaTags(t *testing.T, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestNormalizeProviderAndTargetID(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"": "stub", "  ": "stub", " Ollama ": "ollama", "stub": "stub"} {
		if got := normalizeProvider(in); got != want {
			t.Errorf("normalizeProvider(%q) = %q, want %q", in, got, want)
		}
	}
	if modelTargetID("ollama", "gemma4") != "ollama:gemma4" {
		t.Error("modelTargetID format changed")
	}
}

func TestModelManagerStubProvider(t *testing.T) {
	t.Parallel()
	mgr := NewModelManager(config.ModelConfig{Provider: "", Name: "stub"}, ai.NewSwitchableModel(ai.NewStubModel()))
	if mgr.ActiveID() != "stub:stub" {
		t.Errorf("ActiveID = %q", mgr.ActiveID())
	}
	if targets := mgr.Targets(context.Background()); len(targets) != 1 || targets[0].Provider != "stub" {
		t.Errorf("targets = %+v", targets)
	}
	if _, err := mgr.Activate(context.Background(), "ollama:anything"); !errors.Is(err, system.ErrNotFound) {
		t.Errorf("unknown target: err = %v, want ErrNotFound", err)
	}
	if _, err := mgr.Activate(context.Background(), ""); !errors.Is(err, system.ErrNotFound) {
		t.Errorf("empty id: err = %v, want ErrNotFound", err)
	}
}

func TestModelManagerOllamaTargets(t *testing.T) {
	t.Parallel()
	url := ollamaTags(t, `{"models":[{"name":"gemma4"},{"name":"llama3"}]}`)
	sw := ai.NewSwitchableModel(ai.NewStubModel())
	mgr := NewModelManager(config.ModelConfig{Provider: "ollama", Name: "gemma4", RuntimeURL: url}, sw)

	targets := mgr.Targets(context.Background())
	if len(targets) != 3 || targets[1].ID != "ollama:gemma4" || targets[2].ID != "ollama:llama3" {
		t.Fatalf("targets = %+v", targets)
	}
	got, err := mgr.Activate(context.Background(), "ollama:llama3")
	if err != nil || got.Name != "llama3" || mgr.ActiveID() != "ollama:llama3" {
		t.Errorf("Activate = %+v, %v; active %q", got, err, mgr.ActiveID())
	}
	if _, err := mgr.Activate(context.Background(), "stub:stub"); err != nil || mgr.ActiveID() != "stub:stub" {
		t.Errorf("switching back to stub: %v", err)
	}
}

func TestModelManagerOllamaCatalogUnavailable(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	for name, runtime := range map[string]string{"unreachable": url, "empty catalog": ollamaTags(t, `{"models":[]}`)} {
		mgr := NewModelManager(config.ModelConfig{Provider: "ollama", Name: "gemma4", RuntimeURL: runtime}, ai.NewSwitchableModel(nil))
		targets := mgr.Targets(context.Background())
		if len(targets) != 2 || targets[1].ID != "ollama:gemma4" || targets[1].Description == "" {
			t.Errorf("%s: targets = %+v; want stub + configured fallback", name, targets)
		}
	}
}

func TestModelManagerActivateWithoutSwitchable(t *testing.T) {
	t.Parallel()
	mgr := NewModelManager(config.ModelConfig{}, nil)
	assertNoPanicAPI(t, "Activate with nil switchable", func() {
		if _, err := mgr.Activate(context.Background(), "stub:stub"); err == nil {
			t.Error("Activate without a switchable model should return an error")
		}
	})
}

func TestModelHandlers(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)

	rec := doJSON(t, handler, http.MethodGet, "/api/v1/models/current", s.token, nil)
	expectStatus(t, rec, http.StatusOK, "current")
	if cur := decodeBody[modelTargetResponse](t, rec); !cur.Active || cur.ID != "stub:stub" {
		t.Errorf("current = %+v", cur)
	}
	expectStatus(t, doJSON(t, handler, http.MethodPost, "/api/v1/models/ollama:missing/activate", s.token, nil), http.StatusNotFound, "activate unknown")

	// Configured model missing from the live catalog: current can't be found.
	url := ollamaTags(t, `{"models":[{"name":"other"}]}`)
	app.Models = NewModelManager(config.ModelConfig{Provider: "ollama", Name: "gemma4", RuntimeURL: url}, ai.NewSwitchableModel(ai.NewStubModel()))
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/models/current", s.token, nil), http.StatusNotFound, "current not in catalog")
	list := decodeBody[[]modelTargetResponse](t, doJSON(t, handler, http.MethodGet, "/api/v1/models", s.token, nil))
	for _, m := range list {
		if m.Active {
			t.Errorf("%s marked active but the active target isn't in the catalog", m.ID)
		}
	}
}

func TestToModelTargetResponse(t *testing.T) {
	t.Parallel()
	target := system.ModelTarget{ID: "a:b", Name: "b", Provider: "a", Description: "d"}
	if r := toModelTargetResponse(target, "a:b"); !r.Active || r.Description != "d" {
		t.Errorf("active response = %+v", r)
	}
	if r := toModelTargetResponse(target, "x:y"); r.Active {
		t.Error("non-active target marked active")
	}
}
