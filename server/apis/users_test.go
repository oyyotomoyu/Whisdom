package apis

import (
	"net/http"
	"strings"
	"testing"

	"github.com/whisdom/server/system"
)

func TestUserHandlers(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)
	email := uniqueEmail()

	rec := doJSON(t, handler, http.MethodPost, "/api/v1/users", s.token, createUserRequest{Name: "New Hire", Email: email, Role: system.RoleTrainer, Password: "long-enough"})
	expectStatus(t, rec, http.StatusCreated, "create user")
	created := decodeBody[userAccountResponse](t, rec)
	if created.Role != system.RoleTrainer || created.Email != email || !created.Active {
		t.Errorf("created = %+v", created)
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Error("response leaked password data")
	}
	// The new account can log in.
	loginAndGetToken(t, handler, email, "long-enough")

	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/users/"+created.ID, s.token, nil), http.StatusOK, "get user")
	if list := decodeBody[[]userAccountResponse](t, doJSON(t, handler, http.MethodGet, "/api/v1/users", s.token, nil)); len(list) != 2 {
		t.Errorf("listed %d users, want 2", len(list))
	}

	rec = doRaw(t, handler, http.MethodPatch, "/api/v1/users/"+created.ID, s.token, "application/json", `{"name":"Renamed","role":"manager","active":false}`)
	expectStatus(t, rec, http.StatusOK, "update user")
	if u := decodeBody[userAccountResponse](t, rec); u.Name != "Renamed" || u.Role != system.RoleManager || u.Active {
		t.Errorf("updated = %+v", u)
	}

	expectStatus(t, doJSON(t, handler, http.MethodDelete, "/api/v1/users/"+created.ID, s.token, nil), http.StatusOK, "delete")
	expectStatus(t, doJSON(t, handler, http.MethodDelete, "/api/v1/users/"+created.ID, s.token, nil), http.StatusNotFound, "delete twice")
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/users/"+created.ID, s.token, nil), http.StatusNotFound, "get deleted")
}

func TestCreateUserRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)
	taken := s.user.Email
	fresh := uniqueEmail()

	cases := []struct {
		name, body string
		want       int
	}{
		{"malformed json", `{"name":`, 400},
		{"unknown field", `{"name":"a","email":"` + fresh + `","role":"user","password":"12345678","admin":true}`, 400},
		{"missing name", `{"email":"` + fresh + `","role":"user","password":"12345678"}`, 400},
		{"missing email", `{"name":"a","role":"user","password":"12345678"}`, 400},
		{"missing role", `{"name":"a","email":"` + fresh + `","password":"12345678"}`, 400},
		{"short password", `{"name":"a","email":"` + fresh + `","role":"user","password":"1234567"}`, 400},
		{"password over 72 bytes", `{"name":"a","email":"` + fresh + `","role":"user","password":"` + strings.Repeat("p", 73) + `"}`, 400},
		{"unknown role", `{"name":"a","email":"` + fresh + `","role":"root","password":"12345678"}`, 400},
		{"duplicate email", `{"name":"a","email":"` + strings.ToUpper(taken) + `","role":"user","password":"12345678"}`, 409},
	}
	for _, tc := range cases {
		if rec := doRaw(t, handler, http.MethodPost, "/api/v1/users", s.token, "application/json", tc.body); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d; body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
	if n := len(app.Store.ListUsers()); n != 1 {
		t.Errorf("rejected requests left %d users, want 1", n)
	}
}

func TestUpdateUserRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	admin := newSession(t, app, handler, system.RoleAdministrator)
	target := newSession(t, app, handler, system.RoleUser)
	path := "/api/v1/users/" + target.user.ID

	cases := []struct {
		name, path, body string
		want             int
	}{
		{"malformed json", path, `{"name":`, 400},
		{"unknown field", path, `{"password":"x"}`, 400},
		{"unknown role", path, `{"role":"root"}`, 400},
		{"email taken", path, `{"email":"` + admin.user.Email + `","role":"manager"}`, 409},
		{"blank email", path, `{"email":"  "}`, 400},
		{"missing user", "/api/v1/users/usr_missing", `{"name":"x"}`, 404},
	}
	for _, tc := range cases {
		if rec := doRaw(t, handler, http.MethodPatch, tc.path, admin.token, "application/json", tc.body); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
	u, _ := app.Store.GetUser(target.user.ID)
	if r, _ := app.Store.GetRole(u.RoleID); r.Name != system.RoleUser || u.Email != target.user.Email {
		t.Errorf("rejected updates changed the user: role %s email %s", r.Name, u.Email)
	}
}

func TestUsersWithMissingRole(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	admin := newSession(t, app, handler, system.RoleAdministrator)
	orphan := newSession(t, app, handler, system.RoleUser)
	u, _ := app.Store.GetUser(orphan.user.ID)
	u.RoleID = "role_deleted"

	if _, err := app.toUserAccount(u); err == nil {
		t.Error("toUserAccount should fail for a missing role")
	}
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/users/"+u.ID, admin.token, nil), http.StatusNotFound, "get orphan")
	list := decodeBody[[]userAccountResponse](t, doJSON(t, handler, http.MethodGet, "/api/v1/users", admin.token, nil))
	if len(list) != 1 || list[0].ID != admin.user.ID {
		t.Errorf("list should skip the orphaned user: %+v", list)
	}
	expectStatus(t, doRaw(t, handler, http.MethodPatch, "/api/v1/users/"+u.ID, admin.token, "application/json", `{"name":"x"}`), http.StatusNotFound, "update orphan")
}
