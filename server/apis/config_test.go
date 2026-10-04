package apis

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/whisdom/server/system"
)

func TestGetConfig(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)
	rec := doJSON(t, handler, http.MethodGet, "/api/v1/config", s.token, nil)
	expectStatus(t, rec, http.StatusOK, "get config")
	if got := decodeBody[configResponse](t, rec); got.TrainingMaterialPath != "/training/default/" {
		t.Errorf("config = %+v", got)
	}
}

func TestUpdateConfigByPathEditor(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	// Managers hold materials.path.edit but not config.manage.
	s := newSession(t, app, handler, system.RoleManager)
	rec := doJSON(t, handler, http.MethodPatch, "/api/v1/config", s.token, updateConfigRequest{TrainingMaterialPath: "/training//faq/"})
	expectStatus(t, rec, http.StatusOK, "manager updates path")
	if got := decodeBody[configResponse](t, rec); got.TrainingMaterialPath != "/training/faq/" {
		t.Errorf("normalized path = %q", got.TrainingMaterialPath)
	}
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
	if got := app.Store.TrainingMaterialPath(); got != "/training/default/" {
		t.Errorf("rejected updates changed path to %q", got)
	}

	rec := httptest.NewRecorder()
	app.handleUpdateConfig(rec, httptest.NewRequest(http.MethodPatch, "/", stringsReader(`{"training_material_path":"/x/"}`)))
	expectStatus(t, rec, http.StatusForbidden, "update config without user in context")
}
