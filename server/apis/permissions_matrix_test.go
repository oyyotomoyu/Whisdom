package apis

import (
	"net/http"
	"testing"

	"github.com/whisdom/server/system"
)

// routeRule is one entry of the permission matrix. anyOf lists the
// permissions that grant access (empty: any authenticated user).
type routeRule struct {
	method, path string
	anyOf        []system.Permission
}

// protectedRoutes must list every protected route in NewRouter. Unknown IDs
// ("x") are fine: an allowed caller gets 400/404, a denied one gets 403.
var protectedRoutes = []routeRule{
	{"POST", "/api/v1/auth/logout", nil},
	{"GET", "/api/v1/auth/me", nil},
	{"GET", "/api/v1/users", []system.Permission{system.PermUsersRead}},
	{"GET", "/api/v1/users/x", []system.Permission{system.PermUsersRead}},
	{"POST", "/api/v1/users", []system.Permission{system.PermUsersManage}},
	{"PATCH", "/api/v1/users/x", []system.Permission{system.PermUsersManage}},
	{"DELETE", "/api/v1/users/x", []system.Permission{system.PermUsersManage}},
	{"GET", "/api/v1/roles", []system.Permission{system.PermRolesRead}},
	{"POST", "/api/v1/roles", []system.Permission{system.PermRolesManage}},
	{"PATCH", "/api/v1/roles/x", []system.Permission{system.PermRolesManage}},
	{"GET", "/api/v1/permissions", []system.Permission{system.PermRolesRead}},
	{"POST", "/api/v1/conversations", []system.Permission{system.PermChatUse}},
	{"GET", "/api/v1/conversations", []system.Permission{system.PermConversationsRead}},
	{"GET", "/api/v1/conversations/x", []system.Permission{system.PermConversationsRead}},
	{"DELETE", "/api/v1/conversations/x", []system.Permission{system.PermConversationsDelete}},
	{"POST", "/api/v1/conversations/x/messages", []system.Permission{system.PermChatUse}},
	{"GET", "/api/v1/materials", []system.Permission{system.PermMaterialsRead}},
	{"GET", "/api/v1/materials/x", []system.Permission{system.PermMaterialsRead}},
	{"GET", "/api/v1/materials/x/status", []system.Permission{system.PermMaterialsRead}},
	{"POST", "/api/v1/materials", []system.Permission{system.PermMaterialsUpload}},
	{"PATCH", "/api/v1/materials/x", []system.Permission{system.PermMaterialsPathEdit}},
	{"DELETE", "/api/v1/materials/x", []system.Permission{system.PermMaterialsDelete}},
	{"POST", "/api/v1/materials/x/process", []system.Permission{system.PermMaterialsUpload}},
	{"POST", "/api/v1/materials/x/reprocess", []system.Permission{system.PermMaterialsUpload}},
	{"GET", "/api/v1/corrections", []system.Permission{system.PermCorrectionsRead}},
	{"GET", "/api/v1/corrections/x", []system.Permission{system.PermCorrectionsRead}},
	{"POST", "/api/v1/corrections", []system.Permission{system.PermCorrectionsCreate}},
	{"POST", "/api/v1/messages/x/corrections", []system.Permission{system.PermCorrectionsCreate}},
	{"PATCH", "/api/v1/corrections/x", []system.Permission{system.PermCorrectionsUpdate}},
	{"DELETE", "/api/v1/corrections/x", []system.Permission{system.PermCorrectionsDelete}},
	{"GET", "/api/v1/config", []system.Permission{system.PermConfigRead}},
	{"PATCH", "/api/v1/config", []system.Permission{system.PermConfigManage, system.PermMaterialsPathEdit}},
	{"GET", "/api/v1/logs", []system.Permission{system.PermLogsRead}},
	{"GET", "/api/v1/models", []system.Permission{system.PermModelsRead}},
	{"GET", "/api/v1/models/current", []system.Permission{system.PermModelsRead}},
	{"POST", "/api/v1/models/x/activate", []system.Permission{system.PermModelsManage}},
	{"POST", "/api/v1/training/jobs", []system.Permission{system.PermTrainingRun}},
	{"GET", "/api/v1/training/jobs", []system.Permission{system.PermTrainingRun}},
	{"GET", "/api/v1/training/jobs/x", []system.Permission{system.PermTrainingRun}},
}

func TestEveryProtectedRouteRejectsMissingOrBadToken(t *testing.T) {
	t.Parallel()
	_, handler := newTestApp(t)
	for _, r := range protectedRoutes {
		for name, token := range map[string]string{"no token": "", "garbage token": "not.a.jwt"} {
			rec := doRaw(t, handler, r.method, r.path, token, "application/json", "{}")
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s with %s = %d, want 401", r.method, r.path, name, rec.Code)
			}
		}
	}
}

func TestPermissionMatrix(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)

	for _, roleName := range []string{system.RoleUser, system.RoleTrainer, system.RoleManager, system.RoleAdministrator} {
		s := newSession(t, app, handler, roleName)
		role, _ := app.Store.RoleByName(roleName)
		held := map[system.Permission]bool{}
		for _, p := range role.Permissions {
			held[p] = true
		}

		for _, r := range protectedRoutes {
			allowed := len(r.anyOf) == 0
			for _, p := range r.anyOf {
				allowed = allowed || held[p]
			}
			// Logout only clears the refresh cookie; the access token keeps
			// working for the remaining routes.
			rec := doRaw(t, handler, r.method, r.path, s.token, "application/json", "{}")
			switch {
			case allowed && (rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized):
				t.Errorf("%s: %s %s = %d, want access", roleName, r.method, r.path, rec.Code)
			case !allowed && rec.Code != http.StatusForbidden:
				t.Errorf("%s: %s %s = %d, want 403", roleName, r.method, r.path, rec.Code)
			case rec.Code >= 500:
				t.Errorf("%s: %s %s = %d (server error) body=%s", roleName, r.method, r.path, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestPublicRoutesNeedNoToken(t *testing.T) {
	t.Parallel()
	_, handler := newTestApp(t)
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/v1/health"},
		{"POST", "/api/v1/auth/login"},
		{"POST", "/api/v1/auth/refresh"},
	} {
		rec := doRaw(t, handler, r.method, r.path, "", "application/json", "{}")
		if rec.Code == http.StatusForbidden || rec.Code >= 500 {
			t.Errorf("%s %s = %d", r.method, r.path, rec.Code)
		}
	}
}

func TestUnknownRoutesAndMethods(t *testing.T) {
	t.Parallel()
	_, handler := newTestApp(t)
	if rec := doRaw(t, handler, "GET", "/api/v1/does-not-exist", "", "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown route = %d, want 404", rec.Code)
	}
	if rec := doRaw(t, handler, "PUT", "/api/v1/health", "", "", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("wrong method = %d, want 405", rec.Code)
	}
}
