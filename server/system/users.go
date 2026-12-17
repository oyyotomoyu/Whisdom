package system

import (
	"errors"
	"fmt"
	"strings"
)

var errEmailRequired = errors.New("email is required")

// emailKey is the case- and whitespace-insensitive form used to index users
// by email. Every read and write of usersByEmail must go through it.
func emailKey(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// CreateUser adds a new account. passwordHash must already be hashed by the
// caller (see auth.go); the store never sees plaintext passwords.
func (s *Store) CreateUser(name, email, passwordHash, roleID string) (*User, error) {
	key := emailKey(email)
	if key == "" {
		return nil, errEmailRequired
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.usersByEmail[key]; exists {
		return nil, fmt.Errorf("%w: email already registered", ErrConflict)
	}
	if _, ok := s.roles[roleID]; !ok {
		return nil, fmt.Errorf("%w: role", ErrNotFound)
	}

	user := &User{
		ID:           NewID("usr"),
		Name:         name,
		Email:        email,
		PasswordHash: passwordHash,
		RoleID:       roleID,
		Active:       true,
		CreatedAt:    timeNow(),
	}
	s.users[user.ID] = user
	s.usersByEmail[key] = user.ID
	return user, nil
}

// ListUsers returns all accounts ordered by name.
func (s *Store) ListUsers() []*User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedByField(s.users, func(a, b *User) bool { return a.Name < b.Name })
}

// GetUser looks up an account by ID.
func (s *Store) GetUser(id string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	return u, nil
}

// GetUserByEmail looks up an account by email, case-insensitively.
func (s *Store) GetUserByEmail(email string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.usersByEmail[emailKey(email)]
	if !ok {
		return nil, ErrNotFound
	}
	user, ok := s.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	return user, nil
}

// UserPatch describes a partial update; nil fields are left unchanged.
type UserPatch struct {
	Name         *string
	Email        *string
	RoleID       *string
	Active       *bool
	PasswordHash *string
}

// UpdateUser applies a partial update to an existing account. Every field is
// validated before any is applied, so a rejected patch changes nothing.
func (s *Store) UpdateUser(id string, patch UserPatch) (*User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, ok := s.users[id]
	if !ok {
		return nil, ErrNotFound
	}

	var newRole *Role
	if patch.RoleID != nil {
		r, ok := s.roles[*patch.RoleID]
		if !ok {
			return nil, fmt.Errorf("%w: role", ErrNotFound)
		}
		newRole = r
	}

	currentRole, hasCurrentRole := s.roles[user.RoleID]
	isCurrentlyAdmin := hasCurrentRole && currentRole.Name == RoleAdministrator
	demotingFromAdmin := isCurrentlyAdmin && newRole != nil && newRole.Name != RoleAdministrator
	disablingAdmin := isCurrentlyAdmin && patch.Active != nil && !*patch.Active
	if (demotingFromAdmin || disablingAdmin) && s.countAdministrators() <= 1 {
		return nil, fmt.Errorf("%w: cannot remove the last administrator", ErrConflict)
	}

	oldKey, newKey := emailKey(user.Email), ""
	if patch.Email != nil {
		newKey = emailKey(*patch.Email)
		if newKey == "" {
			return nil, errEmailRequired
		}
		if ownerID, exists := s.usersByEmail[newKey]; exists && ownerID != user.ID {
			return nil, fmt.Errorf("%w: email already registered", ErrConflict)
		}
	}

	if patch.RoleID != nil {
		user.RoleID = *patch.RoleID
	}
	if patch.Email != nil {
		delete(s.usersByEmail, oldKey)
		s.usersByEmail[newKey] = user.ID
		user.Email = *patch.Email
	}
	if patch.Name != nil {
		user.Name = *patch.Name
	}
	if patch.Active != nil {
		user.Active = *patch.Active
	}
	if patch.PasswordHash != nil {
		user.PasswordHash = *patch.PasswordHash
	}

	return user, nil
}

// DeleteUser removes an account. The last remaining administrator cannot be
// deleted, so the system can never end up with no one able to manage users.
func (s *Store) DeleteUser(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, ok := s.users[id]
	if !ok {
		return ErrNotFound
	}

	if role, ok := s.roles[user.RoleID]; ok && role.Name == RoleAdministrator && s.countAdministrators() <= 1 {
		return fmt.Errorf("%w: cannot delete the last administrator", ErrConflict)
	}

	delete(s.users, id)
	delete(s.usersByEmail, emailKey(user.Email))
	return nil
}

// countAdministrators returns how many accounts currently hold the
// administrator role. Callers must hold s.mu.
func (s *Store) countAdministrators() int {
	count := 0
	for _, u := range s.users {
		if r, ok := s.roles[u.RoleID]; ok && r.Name == RoleAdministrator {
			count++
		}
	}
	return count
}

// ResolveAuthUser expands a User into the public shape carrying its role
// name and resolved permission list.
func (s *Store) ResolveAuthUser(u *User) (*AuthUser, error) {
	if u == nil {
		return nil, ErrNotFound
	}
	role, err := s.GetRole(u.RoleID)
	if err != nil {
		return nil, err
	}
	return &AuthUser{
		ID:          u.ID,
		Name:        u.Name,
		Email:       u.Email,
		Role:        role.Name,
		Permissions: role.Permissions,
	}, nil
}
