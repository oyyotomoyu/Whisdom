package apis

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/whisdom/server/system"
)

func refreshCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == refreshCookieName {
			return c
		}
	}
	return nil
}

func doRefresh(t *testing.T, handler http.Handler, cookieValue string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	if cookieValue != "" {
		req.AddCookie(&http.Cookie{Name: refreshCookieName, Value: cookieValue})
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestLoginSuccessSetsRefreshCookie(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	email := uniqueEmail()
	createTestUser(t, app, system.RoleTrainer, email, "good-password")

	rec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/login", "", loginRequest{Username: email, Password: "good-password"})
	expectStatus(t, rec, http.StatusOK, "login")
	resp := decodeBody[loginResponse](t, rec)
	if resp.AccessToken == "" || resp.User == nil || resp.User.Role != system.RoleTrainer || resp.User.Email != email {
		t.Errorf("login response = %+v", resp)
	}
	c := refreshCookie(rec)
	if c == nil || c.Value == "" || !c.HttpOnly || c.Path != "/api/v1/auth" || c.MaxAge <= 0 {
		t.Errorf("refresh cookie = %+v", c)
	}
}

func TestLoginRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	email := uniqueEmail()
	u := createTestUser(t, app, system.RoleUser, email, "good-password")

	cases := []struct {
		name, body string
		want       int
	}{
		{"malformed json", `{"username":`, http.StatusBadRequest},
		{"unknown field", `{"username":"a","password":"b","admin":true}`, http.StatusBadRequest},
		{"empty body", ``, http.StatusBadRequest},
		{"array body", `[]`, http.StatusBadRequest},
		{"empty credentials", `{}`, http.StatusUnauthorized},
		{"unknown user", `{"username":"` + uniqueEmail() + `","password":"good-password"}`, http.StatusUnauthorized},
		{"wrong password", `{"username":"` + email + `","password":"nope"}`, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		rec := doRaw(t, handler, http.MethodPost, "/api/v1/auth/login", "", "application/json", tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
		if refreshCookie(rec) != nil {
			t.Errorf("%s: failed login must not set a refresh cookie", tc.name)
		}
	}

	active := false
	app.Store.UpdateUser(u.ID, system.UserPatch{Active: &active})
	rec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/login", "", loginRequest{Username: email, Password: "good-password"})
	expectStatus(t, rec, http.StatusForbidden, "disabled account login")
}

func TestLogoutClearsCookie(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleUser)
	rec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/logout", s.token, nil)
	expectStatus(t, rec, http.StatusOK, "logout")
	if c := refreshCookie(rec); c == nil || c.MaxAge >= 0 || c.Value != "" {
		t.Errorf("logout cookie = %+v, want an expired empty cookie", c)
	}
}

func TestLogoutWithoutUserInContext(t *testing.T) {
	t.Parallel()
	app, _ := newTestApp(t)
	rec := httptest.NewRecorder()
	app.handleLogout(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	expectStatus(t, rec, http.StatusOK, "logout without user")
}

func TestRefreshRotatesTokens(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	email := uniqueEmail()
	createTestUser(t, app, system.RoleUser, email, "good-password")
	login := doJSON(t, handler, http.MethodPost, "/api/v1/auth/login", "", loginRequest{Username: email, Password: "good-password"})

	rec := doRefresh(t, handler, refreshCookie(login).Value)
	expectStatus(t, rec, http.StatusOK, "refresh")
	resp := decodeBody[refreshResponse](t, rec)
	if resp.AccessToken == "" || refreshCookie(rec) == nil {
		t.Error("refresh should return an access token and rotate the cookie")
	}
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/auth/me", resp.AccessToken, nil), http.StatusOK, "me with refreshed token")
}

func TestRefreshRejectsInvalidTokens(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleUser)

	expired, _ := system.IssueToken(app.Config.JWTSecret, s.user.ID, system.TokenRefresh, -time.Minute)
	forged, _ := system.IssueToken("other-secret", s.user.ID, system.TokenRefresh, time.Hour)
	ghost, _ := system.IssueToken(app.Config.JWTSecret, "usr_ghost", system.TokenRefresh, time.Hour)

	cases := map[string]string{
		"missing cookie":          "",
		"garbage":                 "abc",
		"expired":                 expired,
		"wrong secret":            forged,
		"access token as refresh": s.token,
		"user does not exist":     ghost,
	}
	for name, value := range cases {
		if rec := doRefresh(t, handler, value); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, rec.Code)
		}
	}

	valid, _ := system.IssueToken(app.Config.JWTSecret, s.user.ID, system.TokenRefresh, time.Hour)
	active := false
	app.Store.UpdateUser(s.user.ID, system.UserPatch{Active: &active})
	if rec := doRefresh(t, handler, valid); rec.Code != http.StatusUnauthorized {
		t.Errorf("disabled user refresh: status %d, want 401", rec.Code)
	}
}

func TestMe(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleManager)
	rec := doJSON(t, handler, http.MethodGet, "/api/v1/auth/me", s.token, nil)
	expectStatus(t, rec, http.StatusOK, "me")
	me := decodeBody[system.AuthUser](t, rec)
	if me.ID != s.user.ID || me.Role != system.RoleManager || len(me.Permissions) == 0 {
		t.Errorf("me = %+v", me)
	}

	direct := httptest.NewRecorder()
	app.handleMe(direct, httptest.NewRequest(http.MethodGet, "/", nil))
	expectStatus(t, direct, http.StatusUnauthorized, "me without user in context")
}

func TestIssueTokenPair(t *testing.T) {
	t.Parallel()
	app, _ := newTestApp(t)
	access, refresh, err := app.issueTokenPair("usr_pair")
	if err != nil {
		t.Fatal(err)
	}
	a, err1 := system.ParseToken(app.Config.JWTSecret, access)
	r, err2 := system.ParseToken(app.Config.JWTSecret, refresh)
	if err1 != nil || err2 != nil || a.Type != system.TokenAccess || r.Type != system.TokenRefresh || a.Subject != "usr_pair" {
		t.Errorf("pair = %+v / %+v (%v, %v)", a, r, err1, err2)
	}
}

func TestRefreshCookieHelpers(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	setRefreshCookie(rec, "v", time.Hour)
	if c := refreshCookie(rec); c == nil || c.Value != "v" || c.MaxAge != 3600 || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("set cookie = %+v", c)
	}
	rec = httptest.NewRecorder()
	clearRefreshCookie(rec)
	if c := refreshCookie(rec); c == nil || c.MaxAge >= 0 {
		t.Errorf("clear cookie = %+v", c)
	}
}
