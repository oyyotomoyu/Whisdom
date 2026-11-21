package apis

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/whisdom/server/storage"
	"github.com/whisdom/server/system"
)

func TestGetConfig(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)
	rec := doJSON(t, handler, http.MethodGet, "/api/v1/config", s.token, nil)
	expectStatus(t, rec, http.StatusOK, "get config")
	if got := decodeBody[configResponse](t, rec); got.TrainingMaterialPath != app.Store.TrainingMaterialPath() {
		t.Errorf("config = %+v", got)
	}
}

func TestUpdateConfigByAdministrator(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)
	want := storage.NormalizeDestinationPath(t.TempDir())
	rec := doJSON(t, handler, http.MethodPatch, "/api/v1/config", s.token, updateConfigRequest{TrainingMaterialPath: want})
	expectStatus(t, rec, http.StatusOK, "administrator updates path")
	if got := decodeBody[configResponse](t, rec); got.TrainingMaterialPath != want {
		t.Errorf("path = %q, want %q", got.TrainingMaterialPath, want)
	}
	manager := newSession(t, app, handler, system.RoleManager)
	expectStatus(t, doJSON(t, handler, http.MethodPatch, "/api/v1/config", manager.token, updateConfigRequest{TrainingMaterialPath: t.TempDir()}), http.StatusForbidden, "manager cannot update path")
}

func TestUpdateConfigRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	admin := newSession(t, app, handler, system.RoleAdministrator)
	trainer := newSession(t, app, handler, system.RoleTrainer)

	cases := []struct {
		name, token, body string
		want              int
	}{
		{"malformed json", admin.token, `{"training_material_path":`, http.StatusBadRequest},
		{"unknown field", admin.token, `{"training_material_path":"/a/","x":1}`, http.StatusBadRequest},
		{"empty path", admin.token, `{"training_material_path":""}`, http.StatusBadRequest},
		{"relative path", admin.token, `{"training_material_path":"a/b"}`, http.StatusBadRequest},
		{"traversal", admin.token, `{"training_material_path":"/a/../../etc"}`, http.StatusBadRequest},
		{"no permission", trainer.token, `{"training_material_path":"/ok/"}`, http.StatusForbidden},
	}
	for _, tc := range cases {
		if rec := doRaw(t, handler, http.MethodPatch, "/api/v1/config", tc.token, "application/json", tc.body); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
	initial := app.Config.TrainingMaterialPath
	if got := app.Store.TrainingMaterialPath(); got != initial {
		t.Errorf("rejected updates changed path to %q", got)
	}

	rec := httptest.NewRecorder()
	app.handleUpdateConfig(rec, httptest.NewRequest(http.MethodPatch, "/", stringsReader(`{"training_material_path":"/x/"}`)))
	expectStatus(t, rec, http.StatusForbidden, "update config without user in context")
}
