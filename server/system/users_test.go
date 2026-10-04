package system

import (
	"errors"
	"strings"
	"testing"
)

func TestCreateUser(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	email := uniqueEmail(t)
	u, err := s.CreateUser("Ann", email, "hash", mustRole(t, s, RoleUser).ID)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if !strings.HasPrefix(u.ID, "usr_") || !u.Active || u.Email != email || u.PasswordHash != "hash" || u.CreatedAt.IsZero() {
		t.Errorf("unexpected user: %+v", u)
	}
}

func TestCreateUserRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	roleID := mustRole(t, s, RoleUser).ID
	email := uniqueEmail(t)
	if _, err := s.CreateUser("First", email, "h", roleID); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	cases := map[string]struct {
		email, roleID string
		want          error
	}{
		"duplicate email":           {email, roleID, ErrConflict},
		"duplicate, different case": {"  " + strings.ToUpper(email) + " ", roleID, ErrConflict},
		"unknown role":              {uniqueEmail(t), "role_missing", ErrNotFound},
		"empty role":                {uniqueEmail(t), "", ErrNotFound},
	}
	for name, tc := range cases {
		if _, err := s.CreateUser("X", tc.email, "h", tc.roleID); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
	for _, blank := range []string{"", "   "} {
		if _, err := s.CreateUser("X", blank, "h", roleID); err == nil {
			t.Errorf("CreateUser with email %q should fail", blank)
		}
	}
	if got := len(s.ListUsers()); got != 1 {
		t.Errorf("rejected creates left %d users, want 1", got)
	}
}

func TestListUsersSortedByName(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	roleID := mustRole(t, s, RoleUser).ID
	for _, name := range []string{"Carol", "Alice", "Bob"} {
		if _, err := s.CreateUser(name, uniqueEmail(t), "h", roleID); err != nil {
			t.Fatal(err)
		}
	}
	got := s.ListUsers()
	if len(got) != 3 || got[0].Name != "Alice" || got[1].Name != "Bob" || got[2].Name != "Carol" {
		t.Errorf("ListUsers order wrong: %v, %v, %v", got[0].Name, got[1].Name, got[2].Name)
	}
}

func TestGetUserAndByEmail(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	u := mustCreateUser(t, s, RoleUser)

	if got, err := s.GetUser(u.ID); err != nil || got != u {
		t.Errorf("GetUser = %v, %v", got, err)
	}
	if got, err := s.GetUserByEmail("  " + strings.ToUpper(u.Email) + "\t"); err != nil || got != u {
		t.Errorf("GetUserByEmail case/space-insensitive = %v, %v", got, err)
	}
	for _, id := range []string{"", "usr_missing"} {
		if _, err := s.GetUser(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetUser(%q): err = %v", id, err)
		}
	}
	for _, email := range []string{"", "missing@unit.test"} {
		if _, err := s.GetUserByEmail(email); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetUserByEmail(%q): err = %v", email, err)
		}
	}
}

func TestUpdateUserAllFields(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	u := mustCreateUser(t, s, RoleUser)
	oldEmail := u.Email

	name, email, hash := "Renamed", uniqueEmail(t), "new-hash"
	active := false
	roleID := mustRole(t, s, RoleManager).ID
	got, err := s.UpdateUser(u.ID, UserPatch{Name: &name, Email: &email, RoleID: &roleID, Active: &active, PasswordHash: &hash})
	if err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if got.Name != name || got.Email != email || got.RoleID != roleID || got.Active || got.PasswordHash != hash {
		t.Errorf("not all fields applied: %+v", got)
	}
	if _, err := s.GetUserByEmail(oldEmail); !errors.Is(err, ErrNotFound) {
		t.Error("old email should no longer resolve")
	}
	if found, err := s.GetUserByEmail(email); err != nil || found.ID != u.ID {
		t.Error("new email should resolve to the user")
	}
	// The old email is free again.
	if _, err := s.CreateUser("New", oldEmail, "h", roleID); err != nil {
		t.Errorf("old email should be reusable: %v", err)
	}
}

func TestUpdateUserEmailCaseOnlyChange(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	u := mustCreateUser(t, s, RoleUser)
	upper := strings.ToUpper(u.Email)
	if _, err := s.UpdateUser(u.ID, UserPatch{Email: &upper}); err != nil {
		t.Errorf("changing only the case of your own email should not conflict: %v", err)
	}
}

func TestUpdateUserRejectsInvalidInputAtomically(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	u := mustCreateUser(t, s, RoleUser)
	other := mustCreateUser(t, s, RoleUser)
	origRole, origEmail := u.RoleID, u.Email

	name := "x"
	if _, err := s.UpdateUser("usr_missing", UserPatch{Name: &name}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing user: err = %v, want ErrNotFound", err)
	}

	badRole := "role_missing"
	newName := "Should Not Apply"
	if _, err := s.UpdateUser(u.ID, UserPatch{RoleID: &badRole, Name: &newName}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown role: err = %v, want ErrNotFound", err)
	}

	// A valid role change combined with a conflicting email must apply neither.
	managerID := mustRole(t, s, RoleManager).ID
	taken := other.Email
	if _, err := s.UpdateUser(u.ID, UserPatch{RoleID: &managerID, Email: &taken}); !errors.Is(err, ErrConflict) {
		t.Errorf("email conflict: err = %v, want ErrConflict", err)
	}

	blank := "  "
	if _, err := s.UpdateUser(u.ID, UserPatch{Email: &blank}); err == nil {
		t.Error("blank email should be rejected")
	}

	if u.RoleID != origRole || u.Email != origEmail || u.Name == newName {
		t.Errorf("rejected updates partially applied: role %s->%s email %s->%s name %q",
			origRole, u.RoleID, origEmail, u.Email, u.Name)
	}
}

func TestDeleteUserFreesEmail(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	roleID := mustRole(t, s, RoleUser).ID
	email := " Spaced." + uniqueEmail(t) + " "
	u, err := s.CreateUser("Del", email, "h", roleID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(u.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if _, err := s.GetUser(u.ID); !errors.Is(err, ErrNotFound) {
		t.Error("user still present")
	}
	if _, err := s.GetUserByEmail(email); !errors.Is(err, ErrNotFound) {
		t.Errorf("email of deleted user still resolves: %v", err)
	}
	if _, err := s.CreateUser("Again", email, "h", roleID); err != nil {
		t.Errorf("email of deleted user should be reusable: %v", err)
	}
	if err := s.DeleteUser(u.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
}

func TestResolveAuthUser(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	u := mustCreateUser(t, s, RoleTrainer)
	au, err := s.ResolveAuthUser(u)
	if err != nil {
		t.Fatalf("ResolveAuthUser: %v", err)
	}
	if au.ID != u.ID || au.Email != u.Email || au.Role != RoleTrainer || len(au.Permissions) == 0 {
		t.Errorf("auth user = %+v", au)
	}

	orphan := &User{ID: "usr_orphan", RoleID: "role_missing"}
	if _, err := s.ResolveAuthUser(orphan); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing role: err = %v, want ErrNotFound", err)
	}

	assertNoPanic(t, "ResolveAuthUser(nil)", func() {
		if _, err := s.ResolveAuthUser(nil); err == nil {
			t.Error("ResolveAuthUser(nil) should return an error")
		}
	})
}
