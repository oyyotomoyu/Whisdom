package apis

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/whisdom/server/system"
)

func TestCurrentUserHelpers(t *testing.T) {
	t.Parallel()
	if u, ok := currentUser(context.Background()); ok || u != nil {
		t.Error("empty context should have no user")
	}
	ctx := context.WithValue(context.Background(), ctxUserKey, "not a user")
	if _, ok := currentUser(ctx); ok {
		t.Error("wrong-typed value should not count as a user")
	}
	if id := currentUserID(httptest.NewRequest(http.MethodGet, "/", nil)); id != "" {
		t.Errorf("currentUserID without auth = %q", id)
	}
}

func TestBearerToken(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"":                 "",
		"Bearer abc":       "abc",
		"Bearer   abc  ":   "abc",
		"bearer abc":       "",
		"Basic dXNlcg==":   "",
		"Bearer":           "",
		"Token Bearer abc": "",
	}
	for header, want := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		if got := bearerToken(req); got != want {
			t.Errorf("bearerToken(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestRequireAuthRejectsBadTokens(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleUser)
	secret := app.Config.JWTSecret

	refresh, _ := system.IssueToken(secret, s.user.ID, system.TokenRefresh, time.Hour)
	expired, _ := system.IssueToken(secret, s.user.ID, system.TokenAccess, -time.Minute)
	foreign, _ := system.IssueToken("other", s.user.ID, system.TokenAccess, time.Hour)
	ghost, _ := system.IssueToken(secret, "usr_ghost", system.TokenAccess, time.Hour)

	for name, tok := range map[string]string{
		"refresh token used as access": refresh,
		"expired":                      expired,
		"wrong secret":                 foreign,
		"deleted user":                 ghost,
	} {
		if rec := doJSON(t, handler, http.MethodGet, "/api/v1/auth/me", tok, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, rec.Code)
		}
	}

	active := false
	app.Store.UpdateUser(s.user.ID, system.UserPatch{Active: &active})
	if rec := doJSON(t, handler, http.MethodGet, "/api/v1/auth/me", s.token, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("disabled user's still-valid token: status %d, want 401", rec.Code)
	}
}

func TestRequireAuthRoleResolutionFailure(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleUser)
	// Simulate a user whose role no longer exists.
	u, _ := app.Store.GetUser(s.user.ID)
	u.RoleID = "role_deleted"
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/auth/me", s.token, nil), http.StatusInternalServerError, "orphaned role")
}

func TestRequirePermissionWithoutUser(t *testing.T) {
	t.Parallel()
	app, _ := newTestApp(t)
	called := false
	h := app.requirePermission(system.PermChatUse)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusUnauthorized || called {
		t.Errorf("status %d, handler called %v; want 401 and not called", rec.Code, called)
	}
}

func TestHasAnyPermission(t *testing.T) {
	t.Parallel()
	u := &system.AuthUser{Permissions: []system.Permission{system.PermChatUse, system.PermLogsRead}}
	if !hasAnyPermission(u, system.PermUsersManage, system.PermLogsRead) {
		t.Error("should match the second permission")
	}
	if hasAnyPermission(u, system.PermUsersManage) {
		t.Error("should not match a permission the user lacks")
	}
	if hasAnyPermission(u) {
		t.Error("no permissions requested should not grant access")
	}
	assertNoPanicAPI(t, "hasAnyPermission(nil)", func() {
		if hasAnyPermission(nil, system.PermChatUse) {
			t.Error("nil user should have no permissions")
		}
	})
}

func TestRecoverMiddlewareTurnsPanicInto500(t *testing.T) {
	t.Parallel()
	app, _ := newTestApp(t)
	h := app.public(func(http.ResponseWriter, *http.Request) { panic("handler bug") })
	rec := httptest.NewRecorder()
	assertNoPanicAPI(t, "panicking handler", func() {
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	})
	expectStatus(t, rec, http.StatusInternalServerError, "recovered panic")
}

func TestProtectedChainsPermissions(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleUser)
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }

	req := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "Bearer "+s.token)
		return r
	}
	rec := httptest.NewRecorder()
	app.protected(ok, system.PermChatUse, system.PermConversationsRead).ServeHTTP(rec, req())
	if rec.Code != http.StatusTeapot {
		t.Errorf("user holding both permissions: status %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	app.protected(ok, system.PermChatUse, system.PermUsersManage).ServeHTTP(rec, req())
	if rec.Code != http.StatusForbidden {
		t.Errorf("user missing one of two permissions: status %d, want 403", rec.Code)
	}
}

func assertNoPanicAPI(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s panicked: %v", name, r)
		}
	}()
	fn()
}
