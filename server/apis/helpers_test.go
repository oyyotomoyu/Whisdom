package apis

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/whisdom/server/ai"
	"github.com/whisdom/server/system"
)

// uniqueEmail returns an email address no other test (or earlier run) uses.
func uniqueEmail() string { return system.NewID("user") + "@unit.test" }

// session is a logged-in user created for one test.
type session struct {
	user  *system.User
	token string
}

// newSession creates a user with roleName and a unique email, logs in through
// the real endpoint, and returns its access token.
func newSession(t *testing.T, app *App, handler http.Handler, roleName string) session {
	t.Helper()
	email := uniqueEmail()
	user := createTestUser(t, app, roleName, email, "unit-test-password")
	return session{user: user, token: loginAndGetToken(t, handler, email, "unit-test-password")}
}

// doRaw sends a request with a raw body and content type.
func doRaw(t *testing.T, handler http.Handler, method, path, token, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// decodeBody unmarshals a JSON response body into T.
func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %T from %q: %v", v, rec.Body.String(), err)
	}
	return v
}

// expectStatus fails the test when rec.Code isn't want.
func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int, what string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s: status %d, want %d; body=%s", what, rec.Code, want, rec.Body.String())
	}
}

// multipartUpload builds a multipart body with an optional file part and
// form fields.
func multipartUpload(t *testing.T, filename, content string, fields map[string]string) (string, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if filename != "" {
		part, err := w.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		part.Write([]byte(content))
	}
	w.Close()
	return w.FormDataContentType(), buf.String()
}

// waitFor polls cond until it returns true or the deadline passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func waitMaterialStatus(t *testing.T, app *App, id string, want system.MaterialStatus) {
	t.Helper()
	waitFor(t, "material "+id+" "+string(want), func() bool {
		m, err := app.Store.GetMaterial(id)
		return err == nil && m.Status == want
	})
}

// scriptedModel is an ai.ModelService with configurable failures.
type scriptedModel struct {
	genErr, sumErr error
	answer, title  string
}

func (m *scriptedModel) Generate(ctx context.Context, req ai.GenerateRequest) (ai.GenerateResponse, error) {
	if m.genErr != nil {
		return ai.GenerateResponse{}, m.genErr
	}
	return ai.GenerateResponse{Answer: m.answer}, nil
}

func (m *scriptedModel) Summarize(ctx context.Context, content string) (string, error) {
	return m.title, m.sumErr
}

// failingRAG is an ai.RAGService that always fails.
type failingRAG struct{}

func (failingRAG) Retrieve(ctx context.Context, query string) ([]ai.ContextChunk, error) {
	return nil, errors.New("vector store offline")
}

// instantRunner finishes training jobs immediately.
type instantRunner struct{}

func (instantRunner) Run(ctx context.Context, job system.TrainingJob, m []*system.Material, c []*system.Correction) error {
	return nil
}
