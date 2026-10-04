package apis

import (
	"net/http"
	"testing"

	"github.com/whisdom/server/system"
)

func TestRoleHandlers(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)

	roles := decodeBody[[]system.Role](t, doJSON(t, handler, http.MethodGet, "/api/v1/roles", s.token, nil))
	if len(roles) != 4 {
		t.Errorf("listed %d roles, want 4", len(roles))
	}
	perms := decodeBody[[]string](t, doJSON(t, handler, http.MethodGet, "/api/v1/permissions", s.token, nil))
	if len(perms) != len(system.AllPermissions) {
		t.Errorf("listed %d permissions, want %d", len(perms), len(system.AllPermissions))
	}

	rec := doJSON(t, handler, http.MethodPost, "/api/v1/roles", s.token, createRoleRequest{Name: "support", Permissions: []system.Permission{system.PermChatUse}})
	expectStatus(t, rec, http.StatusCreated, "create role")
	role := decodeBody[system.Role](t, rec)

	rec = doRaw(t, handler, http.MethodPatch, "/api/v1/roles/"+role.ID, s.token, "application/json", `{"name":"support-2","permissions":["logs.read"]}`)
	expectStatus(t, rec, http.StatusOK, "update role")
	if r := decodeBody[system.Role](t, rec); r.Name != "support-2" || len(r.Permissions) != 1 {
		t.Errorf("updated = %+v", r)
	}
}

func TestCreateRoleRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)
	cases := []struct {
		name, body string
		want       int
	}{
		{"malformed json", `{"name":`, 400},
		{"unknown field", `{"name":"x","id":"role_forced"}`, 400},
		{"empty name", `{"name":"","permissions":[]}`, 400},
		{"blank name", `{"name":"   ","permissions":[]}`, 400},
		{"unknown permission", `{"name":"x","permissions":["root"]}`, 400},
		{"duplicate name", `{"name":"administrator","permissions":[]}`, 409},
	}
	for _, tc := range cases {
		if rec := doRaw(t, handler, http.MethodPost, "/api/v1/roles", s.token, "application/json", tc.body); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
	if n := len(app.Store.ListRoles()); n != 4 {
		t.Errorf("rejected requests left %d roles, want 4", n)
	}
}

func TestUpdateRoleRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)
	user, _ := app.Store.RoleByName(system.RoleUser)
	path := "/api/v1/roles/" + user.ID
	cases := []struct {
		name, path, body string
		want             int
	}{
		{"malformed json", path, `{"name":`, 400},
		{"unknown field", path, `{"id":"x"}`, 400},
		{"unknown permission", path, `{"permissions":["root"]}`, 400},
		{"rename to existing", path, `{"name":"administrator"}`, 409},
		{"blank name", path, `{"name":" "}`, 400},
		{"missing role", "/api/v1/roles/role_missing", `{"name":"x"}`, 404},
	}
	for _, tc := range cases {
		if rec := doRaw(t, handler, http.MethodPatch, tc.path, s.token, "application/json", tc.body); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
	if r, _ := app.Store.GetRole(user.ID); r.Name != system.RoleUser {
		t.Errorf("rejected updates renamed the role to %q", r.Name)
	}
}
