package ai

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/whisdom/server/config"
)

func TestNewOllamaModelDefaults(t *testing.T) {
	t.Parallel()
	m := NewOllamaModel(config.ModelConfig{})
	if m.runtimeURL != "http://127.0.0.1:11434" || m.model != "gemma4" || m.client == nil {
		t.Errorf("defaults = %+v", m)
	}
	m = NewOllamaModel(config.ModelConfig{RuntimeURL: "http://h:2//", Name: " llama ", Temperature: 0.5})
	if m.runtimeURL != "http://h:2" || m.model != "llama" || m.temperature != 0.5 {
		t.Errorf("custom = %+v", m)
	}
}

func TestOllamaGenerateSuccess(t *testing.T) {
	t.Parallel()
	var sent map[string]any
	srv := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		sent = body
		w.Write([]byte(`{"message":{"role":"assistant","content":"  grounded answer  "}}`))
	})
	m := NewOllamaModel(config.ModelConfig{RuntimeURL: srv.URL, Name: "gemma4"})
	resp, err := m.Generate(context.Background(), GenerateRequest{
		Message: " question ",
		Context: []ContextChunk{{Name: "doc", Text: "fact"}},
		History: []HistoryTurn{{Role: "user", Content: "earlier"}},
	})
	if err != nil || resp.Answer != "grounded answer" {
		t.Fatalf("Generate = %q, %v", resp.Answer, err)
	}
	if sent["model"] != "gemma4" || sent["stream"] != false {
		t.Errorf("request body = %v", sent)
	}
	msgs, _ := sent["messages"].([]any)
	if len(msgs) != 3 {
		t.Errorf("sent %d messages, want system + history + user", len(msgs))
	}
}

// TestOllamaGenerateWithoutContextStillCallsModel ensures small talk (e.g.
// "hi") still reaches the model and gets a real reply even when RAG found no
// matching library chunks; only substantive questions without grounding are
// expected to be refused, and that's a model-prompting concern, not a gate
// here (see libraryOnlySystemPrompt).
func TestOllamaGenerateWithoutContextStillCallsModel(t *testing.T) {
	t.Parallel()
	var sent map[string]any
	srv := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		sent = body
		w.Write([]byte(`{"message":{"role":"assistant","content":"Hello!"}}`))
	})
	m := NewOllamaModel(config.ModelConfig{RuntimeURL: srv.URL})
	resp, err := m.Generate(context.Background(), GenerateRequest{Message: "hi"})
	if err != nil || resp.Answer != "Hello!" {
		t.Errorf("Generate = %q, %v; want the model's reply", resp.Answer, err)
	}
	msgs, _ := sent["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("sent %d messages, want system + user", len(msgs))
	}
	system, _ := msgs[0].(map[string]any)
	if !strings.Contains(system["content"].(string), "none retrieved") {
		t.Errorf("system prompt = %v; want it to note no context was retrieved", system["content"])
	}
}

func TestOllamaGenerateErrors(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"http error with message": {500, `{"error":"out of memory"}`, "out of memory"},
		"http error no message":   {404, `{}`, "404"},
		"error field with 200":    {200, `{"error":"model unloaded"}`, "model unloaded"},
		"empty answer":            {200, `{"message":{"content":"   "}}`, "empty answer"},
		"invalid json":            {200, `nope`, "decode"},
	}
	ctxReq := GenerateRequest{Message: "q", Context: []ContextChunk{{Name: "d"}}}
	for name, tc := range cases {
		srv := stubServer(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
			w.WriteHeader(tc.status)
			w.Write([]byte(tc.body))
		})
		m := NewOllamaModel(config.ModelConfig{RuntimeURL: srv.URL})
		if _, err := m.Generate(context.Background(), ctxReq); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want containing %q", name, err, tc.want)
		}
	}

	if _, err := NewOllamaModel(config.ModelConfig{RuntimeURL: unreachableURL(t)}).Generate(context.Background(), ctxReq); err == nil {
		t.Error("unreachable runtime should fail")
	}
	if _, err := NewOllamaModel(config.ModelConfig{RuntimeURL: "http://bad host"}).Generate(context.Background(), ctxReq); err == nil {
		t.Error("malformed URL should fail")
	}
	if _, err := NewOllamaModel(config.ModelConfig{}).Generate(canceledContext(), ctxReq); err == nil {
		t.Error("canceled context should fail")
	}
}

func TestOllamaSummarize(t *testing.T) {
	t.Parallel()
	srv := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		w.Write([]byte(`{"message":{"content":" \"Refund Policy\" "}}`))
	})
	m := NewOllamaModel(config.ModelConfig{RuntimeURL: srv.URL})
	got, err := m.Summarize(context.Background(), "How do refunds work?")
	if err != nil || got != "Refund Policy" {
		t.Errorf("Summarize = %q, %v", got, err)
	}

	never := NewOllamaModel(config.ModelConfig{RuntimeURL: stubServer(t, failIfCalled(t)).URL})
	if got, err := never.Summarize(context.Background(), "   "); got != "" || err != nil {
		t.Errorf("blank content = %q, %v; want empty without a request", got, err)
	}
	if _, err := never.Summarize(canceledContext(), "x"); err == nil {
		t.Error("canceled context should fail")
	}
}

func TestOllamaSummarizeErrors(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"http error with message": {500, `{"error":"boom"}`, "boom"},
		"http error no message":   {503, `{}`, "503"},
		"error field with 200":    {200, `{"error":"unloaded"}`, "unloaded"},
		"invalid json":            {200, `{{`, "decode"},
	}
	for name, tc := range cases {
		srv := stubServer(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
			w.WriteHeader(tc.status)
			w.Write([]byte(tc.body))
		})
		m := NewOllamaModel(config.ModelConfig{RuntimeURL: srv.URL})
		if _, err := m.Summarize(context.Background(), "x"); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want containing %q", name, err, tc.want)
		}
	}
	if _, err := NewOllamaModel(config.ModelConfig{RuntimeURL: unreachableURL(t)}).Summarize(context.Background(), "x"); err == nil {
		t.Error("unreachable runtime should fail")
	}
	if _, err := NewOllamaModel(config.ModelConfig{RuntimeURL: "http://bad host"}).Summarize(context.Background(), "x"); err == nil {
		t.Error("malformed URL should fail")
	}
}

func TestOllamaMessagesFiltersHistory(t *testing.T) {
	t.Parallel()
	m := NewOllamaModel(config.ModelConfig{})
	msgs := m.messages(GenerateRequest{
		Message: "  now  ",
		History: []HistoryTurn{
			{Role: "user", Content: "kept"},
			{Role: "system", Content: "injected system prompt"},
			{Role: "assistant", Content: "   "},
			{Role: "tool", Content: "dropped"},
			{Role: "assistant", Content: " reply "},
		},
	})
	if len(msgs) != 4 {
		t.Fatalf("got %d messages: %+v", len(msgs), msgs)
	}
	if msgs[0].Role != "system" || msgs[1].Content != "kept" || msgs[2].Content != "reply" || msgs[3].Content != "now" {
		t.Errorf("messages = %+v", msgs)
	}
}

func TestLibraryOnlySystemPrompt(t *testing.T) {
	t.Parallel()
	p := libraryOnlySystemPrompt([]ContextChunk{{Name: "a.md", Text: " body "}, {Name: "b.md", Text: "  "}})
	if !strings.Contains(p, libraryOnlyRefusal) || !strings.Contains(p, "[1] a.md\nbody\n") || !strings.Contains(p, "[2] b.md\n") {
		t.Errorf("prompt = %q", p)
	}
	if p := libraryOnlySystemPrompt(nil); !strings.Contains(p, "Library context:") {
		t.Errorf("empty prompt = %q", p)
	}
}
