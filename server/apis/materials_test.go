package apis

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whisdom/server/storage"
	"github.com/whisdom/server/system"
)

func TestUploadMaterialFile(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleTrainer)

	ct, body := multipartUpload(t, "Refund Policy.MD", "Refunds take five days.", map[string]string{"destination_path": "/rag//policies/"})
	rec := doRaw(t, handler, http.MethodPost, "/api/v1/materials", s.token, ct, body)
	expectStatus(t, rec, http.StatusCreated, "upload")
	m := decodeBody[materialResponse](t, rec)
	if m.Filename != "Refund_Policy.MD" || m.Type != "md" || m.SourceType != "upload" || m.SourceLocation != "Refund_Policy.MD" ||
		m.DestinationPath != "/rag/policies/" || m.UploadedBy != "Test User" {
		t.Errorf("material = %+v", m)
	}
	waitMaterialStatus(t, app, m.ID, system.MaterialReady)

	stored := filepath.Join(storage.MaterialsDir(app.Config.DataDir, m.ID), "Refund_Policy.MD")
	if b, err := os.ReadFile(stored); err != nil || string(b) != "Refunds take five days." {
		t.Errorf("stored file = %q, %v", b, err)
	}

	rec = doJSON(t, handler, http.MethodGet, "/api/v1/materials/"+m.ID+"/status", s.token, nil)
	expectStatus(t, rec, http.StatusOK, "status")
	if st := decodeBody[materialProcessingStatusResponse](t, rec); st.Processing.Embedding != "completed" {
		t.Errorf("status = %+v", st)
	}
}

func TestUploadMaterialDefaults(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleTrainer)
	ct, body := multipartUpload(t, "README", "x", map[string]string{"destination_path": "/rag/", "source_location": "https://wiki.local/readme"})
	rec := doRaw(t, handler, http.MethodPost, "/api/v1/materials", s.token, ct, body)
	expectStatus(t, rec, http.StatusCreated, "upload without extension")
	m := decodeBody[materialResponse](t, rec)
	if m.Type != "file" || m.SourceLocation != "https://wiki.local/readme" {
		t.Errorf("material = %+v", m)
	}
	waitMaterialStatus(t, app, m.ID, system.MaterialReady)
}

func TestUploadMaterialRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleTrainer)

	noFileCT, noFile := multipartUpload(t, "", "", map[string]string{"destination_path": "/rag/"})
	badPathCT, badPath := multipartUpload(t, "a.txt", "x", map[string]string{"destination_path": "../etc"})
	noPathCT, noPath := multipartUpload(t, "a.txt", "x", nil)
	cases := []struct{ name, ct, body string }{
		{"not multipart", "text/plain", "hello"},
		{"no content type", "", "hello"},
		{"broken multipart", "multipart/form-data; boundary=xyz", "--xyz\r\nbroken"},
		{"missing file", noFileCT, noFile},
		{"traversal destination", badPathCT, badPath},
		{"missing destination", noPathCT, noPath},
	}
	for _, tc := range cases {
		if rec := doRaw(t, handler, http.MethodPost, "/api/v1/materials", s.token, tc.ct, tc.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400; body=%s", tc.name, rec.Code, rec.Body.String())
		}
	}
	if n := len(app.Store.ListMaterials()); n != 0 {
		t.Errorf("rejected uploads created %d materials", n)
	}
}

func TestUploadMaterialStorageFailure(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleTrainer)
	blocker := filepath.Join(t.TempDir(), "file-not-dir")
	os.WriteFile(blocker, nil, 0o644)
	app.Config.DataDir = blocker

	ct, body := multipartUpload(t, "a.txt", "x", map[string]string{"destination_path": "/rag/"})
	expectStatus(t, doRaw(t, handler, http.MethodPost, "/api/v1/materials", s.token, ct, body), http.StatusInternalServerError, "unwritable data dir")
	if n := len(app.Store.ListMaterials()); n != 0 {
		t.Errorf("failed upload created %d materials", n)
	}
}

func TestCreateMaterialSourceRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleTrainer)
	for name, body := range map[string]string{
		"malformed json":       `{"source_type":`,
		"unknown field":        `{"source_type":"url","source_location":"https://x.y","destination_path":"/r/","extra":1}`,
		"bad destination":      `{"source_type":"url","source_location":"https://x.y","destination_path":"r"}`,
		"missing source type":  `{"source_location":"https://x.y","destination_path":"/r/"}`,
		"unsupported type":     `{"source_type":"ftp","source_location":"ftp://x.y","destination_path":"/r/"}`,
		"javascript url":       `{"source_type":"url","source_location":"javascript:alert(1)","destination_path":"/r/"}`,
		"relative local path":  `{"source_type":"local_path","source_location":"docs/a.md","destination_path":"/r/"}`,
		"traversal local path": `{"source_type":"local_path","source_location":"/docs/../../etc/passwd","destination_path":"/r/"}`,
	} {
		if rec := doRaw(t, handler, http.MethodPost, "/api/v1/materials", s.token, "application/json", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, rec.Code)
		}
	}
}

func TestValidateMaterialSource(t *testing.T) {
	t.Parallel()
	valid := [][2]string{
		{"local_path", "/srv/docs/a.md"},
		{"wiki_url", "https://wiki.local/page"},
		{"git_url", "http://git.local/repo.git"},
		{"url", "https://example.com"},
	}
	for _, v := range valid {
		if err := validateMaterialSource(v[0], v[1]); err != nil {
			t.Errorf("validateMaterialSource(%q, %q): %v", v[0], v[1], err)
		}
	}
	invalid := [][2]string{
		{"", "/a"},
		{"local_path", ""},
		{"local_path", "   "},
		{"local_path", "/a\x00b"},
		{"local_path", "/a/../b"},
		{"local_path", "relative"},
		{"url", "not a url"},
		{"url", "/just/a/path"},
		{"url", "ftp://host/file"},
		{"wiki_url", "https://"},
		{"smb", "//server/share"},
	}
	for _, v := range invalid {
		if err := validateMaterialSource(v[0], v[1]); err == nil {
			t.Errorf("validateMaterialSource(%q, %q) should fail", v[0], v[1])
		}
	}
}

func TestMaterialNameAndTypeFromSource(t *testing.T) {
	t.Parallel()
	names := map[[2]string]string{
		{"local_path", "/srv/docs/Policy Book.pdf"}:    "Policy_Book.pdf",
		{"url", "https://example.com/docs/guide.html"}: "guide.html",
		{"url", "https://example.com/"}:                "example.com",
		{"url", "https://example.com"}:                 "example.com",
		{"url", "%%%"}:                                 "_",
		{"url", "relative-name"}:                       "relative-name",
	}
	for in, want := range names {
		if got := materialNameFromSource(in[0], in[1]); got != want {
			t.Errorf("materialNameFromSource(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
	if got := materialTypeFromSource("url", "https://x.y/a.PDF"); got != "pdf" {
		t.Errorf("type with extension = %q", got)
	}
	if got := materialTypeFromSource("wiki_url", "https://x.y/page"); got != "wiki_url" {
		t.Errorf("type without extension = %q", got)
	}
}

func TestUpdateMaterial(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleManager)
	id := system.NewID("mat")
	app.Store.CreateMaterialFromSource(id, "a", "url", "u", "U", "/rag/", "url", "https://x.y", "")
	waitMaterialStatus(t, app, id, system.MaterialReady)

	rec := doJSON(t, handler, http.MethodPatch, "/api/v1/materials/"+id, s.token, updateMaterialRequest{DestinationPath: "/rag/new//"})
	expectStatus(t, rec, http.StatusOK, "update")
	if m := decodeBody[materialResponse](t, rec); m.DestinationPath != "/rag/new/" {
		t.Errorf("destination = %q", m.DestinationPath)
	}

	for name, tc := range map[string]struct {
		path, body string
		want       int
	}{
		"malformed json":   {"/api/v1/materials/" + id, `{"destination_path":`, 400},
		"unknown field":    {"/api/v1/materials/" + id, `{"filename":"x"}`, 400},
		"invalid path":     {"/api/v1/materials/" + id, `{"destination_path":"/../x"}`, 400},
		"missing material": {"/api/v1/materials/mat_missing", `{"destination_path":"/ok/"}`, 404},
	} {
		if rec := doRaw(t, handler, http.MethodPatch, tc.path, s.token, "application/json", tc.body); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", name, rec.Code, tc.want)
		}
	}
}

func TestDeleteMaterialRemovesFile(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleManager)
	ct, body := multipartUpload(t, "a.txt", "x", map[string]string{"destination_path": "/rag/"})
	m := decodeBody[materialResponse](t, doRaw(t, handler, http.MethodPost, "/api/v1/materials", s.token, ct, body))
	waitMaterialStatus(t, app, m.ID, system.MaterialReady)

	expectStatus(t, doJSON(t, handler, http.MethodDelete, "/api/v1/materials/"+m.ID, s.token, nil), http.StatusOK, "delete")
	if _, err := os.Stat(storage.MaterialsDir(app.Config.DataDir, m.ID)); !os.IsNotExist(err) {
		t.Error("material directory still on disk")
	}
	expectStatus(t, doJSON(t, handler, http.MethodDelete, "/api/v1/materials/"+m.ID, s.token, nil), http.StatusNotFound, "delete twice")
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/materials/"+m.ID, s.token, nil), http.StatusNotFound, "get after delete")
}

type stuckProcessor struct{}

func (stuckProcessor) Process(ctx context.Context, m *system.Material) ([]system.ProcessedChunk, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

type brokenProcessor struct{}

func (brokenProcessor) Process(ctx context.Context, m *system.Material) ([]system.ProcessedChunk, error) {
	return nil, errors.New("cannot parse")
}

func TestMaterialStatusStages(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleTrainer)

	stage := func(id string) string {
		rec := doJSON(t, handler, http.MethodGet, "/api/v1/materials/"+id+"/status", s.token, nil)
		expectStatus(t, rec, http.StatusOK, "status")
		st := decodeBody[materialProcessingStatusResponse](t, rec)
		if st.Processing.Extraction != st.Processing.Chunking || st.Processing.Chunking != st.Processing.Embedding {
			t.Errorf("stages differ: %+v", st.Processing)
		}
		return st.Processing.Extraction
	}

	app.Store.SetMaterialProcessor(stuckProcessor{})
	stuck := system.NewID("mat")
	app.Store.CreateMaterialFromSource(stuck, "s", "url", "u", "U", "/r/", "url", "https://x.y", "")
	if got := stage(stuck); got != "in_progress" {
		t.Errorf("processing stage = %q", got)
	}

	app.Store.SetMaterialProcessor(brokenProcessor{})
	failed := system.NewID("mat")
	app.Store.CreateMaterialFromSource(failed, "f", "url", "u", "U", "/r/", "url", "https://x.y", "")
	waitMaterialStatus(t, app, failed, system.MaterialFailed)
	if got := stage(failed); got != "failed" {
		t.Errorf("failed stage = %q", got)
	}

	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/materials/mat_missing/status", s.token, nil), http.StatusNotFound, "missing")
}

func TestReprocessMaterial(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleTrainer)
	app.Store.SetMaterialProcessor(brokenProcessor{})
	id := system.NewID("mat")
	app.Store.CreateMaterialFromSource(id, "f", "url", "u", "U", "/r/", "url", "https://x.y/f", "")
	waitMaterialStatus(t, app, id, system.MaterialFailed)

	app.Store.SetMaterialProcessor(stuckProcessor{})
	for _, route := range []string{"process", "reprocess"} {
		rec := doJSON(t, handler, http.MethodPost, "/api/v1/materials/"+id+"/"+route, s.token, nil)
		expectStatus(t, rec, http.StatusOK, route)
		if m := decodeBody[materialResponse](t, rec); m.Status != "processing" {
			t.Errorf("%s: status = %q", route, m.Status)
		}
	}
	expectStatus(t, doJSON(t, handler, http.MethodPost, "/api/v1/materials/mat_missing/process", s.token, nil), http.StatusNotFound, "missing")
}

func TestListAndGetMaterials(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleTrainer)
	if strings.TrimSpace(doJSON(t, handler, http.MethodGet, "/api/v1/materials", s.token, nil).Body.String()) != "[]" {
		t.Error("empty list should be []")
	}
	id := system.NewID("mat")
	app.Store.CreateMaterialFromSource(id, "f", "url", "u", "U", "/r/", "url", "https://x.y/f", "")
	waitMaterialStatus(t, app, id, system.MaterialReady)
	if list := decodeBody[[]materialResponse](t, doJSON(t, handler, http.MethodGet, "/api/v1/materials", s.token, nil)); len(list) != 1 || list[0].ID != id {
		t.Errorf("list = %+v", list)
	}
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/materials/"+id, s.token, nil), http.StatusOK, "get")
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/materials/mat_missing", s.token, nil), http.StatusNotFound, "get missing")
}
