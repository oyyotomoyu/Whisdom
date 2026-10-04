package system

import (
	"errors"
	"testing"
)

func TestListRolesSortedByName(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	roles := s.ListRoles()
	for i := 1; i < len(roles); i++ {
		if roles[i-1].Name > roles[i].Name {
			t.Fatalf("roles not sorted: %q before %q", roles[i-1].Name, roles[i].Name)
		}
	}
}

func TestGetRoleAndRoleByName(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	r := mustRole(t, s, RoleTrainer)
	if got, err := s.GetRole(r.ID); err != nil || got.Name != RoleTrainer {
		t.Errorf("GetRole = %v, %v", got, err)
	}
	if _, err := s.GetRole("role_missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetRole missing: err = %v, want ErrNotFound", err)
	}
	for _, name := range []string{"", "nobody", "USER"} {
		if _, ok := s.RoleByName(name); ok {
			t.Errorf("RoleByName(%q) should not match", name)
		}
	}
}

func TestCreateRole(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	r, err := s.CreateRole("support", []Permission{PermChatUse, PermChatUse, PermLogsRead})
	if err != nil {
		t.Fatalf("CreateRole: %v", err)
	}
	if len(r.Permissions) != 2 {
		t.Errorf("permissions not deduplicated: %v", r.Permissions)
	}
	if _, ok := s.RoleByName("support"); !ok {
		t.Error("created role not found by name")
	}

	if r, err := s.CreateRole("empty-perms", nil); err != nil || len(r.Permissions) != 0 {
		t.Errorf("role with no permissions = %v, %v", r, err)
	}
}

func TestCreateRoleRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	before := len(s.ListRoles())

	if _, err := s.CreateRole("", []Permission{PermChatUse}); err == nil {
		t.Error("CreateRole should reject an empty name")
	}
	if _, err := s.CreateRole("   ", []Permission{PermChatUse}); err == nil {
		t.Error("CreateRole should reject a blank name")
	}
	if _, err := s.CreateRole(RoleUser, nil); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate of a seeded role: err = %v, want ErrConflict", err)
	}
	if got := len(s.ListRoles()); got != before {
		t.Errorf("rejected creates changed role count %d -> %d", before, got)
	}
}

func TestUpdateRole(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	r, _ := s.CreateRole("old-name", []Permission{PermChatUse})

	// nil name and permissions leave the role unchanged.
	if got, err := s.UpdateRole(r.ID, nil, nil); err != nil || got.Name != "old-name" || len(got.Permissions) != 1 {
		t.Fatalf("no-op update = %v, %v", got, err)
	}

	name := "new-name"
	perms := []Permission{PermLogsRead, PermLogsRead}
	got, err := s.UpdateRole(r.ID, &name, &perms)
	if err != nil {
		t.Fatalf("UpdateRole: %v", err)
	}
	if got.Name != "new-name" || len(got.Permissions) != 1 || got.Permissions[0] != PermLogsRead {
		t.Errorf("updated role = %+v", got)
	}
}

func TestUpdateRoleRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	r, _ := s.CreateRole("keep", []Permission{PermChatUse})

	name := "x"
	if _, err := s.UpdateRole("role_missing", &name, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing role: err = %v, want ErrNotFound", err)
	}

	bad := []Permission{"not.real"}
	if _, err := s.UpdateRole(r.ID, &name, &bad); err == nil {
		t.Error("unknown permission should be rejected")
	}

	empty := "  "
	if _, err := s.UpdateRole(r.ID, &empty, nil); err == nil {
		t.Error("blank name should be rejected")
	}

	taken := RoleAdministrator
	if _, err := s.UpdateRole(r.ID, &taken, nil); !errors.Is(err, ErrConflict) {
		t.Errorf("renaming onto an existing role: err = %v, want ErrConflict", err)
	}

	if r.Name != "keep" || len(r.Permissions) != 1 || r.Permissions[0] != PermChatUse {
		t.Errorf("rejected updates changed the role: %+v", r)
	}
}

func TestUpdateRoleKeepSameName(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	r, _ := s.CreateRole("same", nil)
	name := "same"
	if _, err := s.UpdateRole(r.ID, &name, nil); err != nil {
		t.Errorf("renaming a role to its own name should succeed: %v", err)
	}
}

func TestValidatePermissions(t *testing.T) {
	t.Parallel()
	if err := validatePermissions(nil); err != nil {
		t.Errorf("nil: %v", err)
	}
	if err := validatePermissions(AllPermissions); err != nil {
		t.Errorf("all permissions: %v", err)
	}
	for _, bad := range [][]Permission{{""}, {"chat.use", "chat.USE"}, {"system.manage "}} {
		if err := validatePermissions(bad); err == nil {
			t.Errorf("validatePermissions(%q) should fail", bad)
		}
	}
}
