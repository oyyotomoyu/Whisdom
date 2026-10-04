package system

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword(hash, "correct horse battery staple") {
		t.Error("VerifyPassword should accept the correct password")
	}
	if VerifyPassword(hash, "wrong password") {
		t.Error("VerifyPassword should reject an incorrect password")
	}
}

func TestIssueAndParseToken(t *testing.T) {
	secret := "test-secret"

	token, err := IssueToken(secret, "usr_123", TokenAccess, time.Minute)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}

	claims, err := ParseToken(secret, token)
	if err != nil {
		t.Fatalf("ParseToken: %v", err)
	}
	if claims.Subject != "usr_123" {
		t.Errorf("Subject = %q, want usr_123", claims.Subject)
	}
	if claims.Type != TokenAccess {
		t.Errorf("Type = %q, want %q", claims.Type, TokenAccess)
	}
}

func TestParseTokenRejectsExpired(t *testing.T) {
	token, err := IssueToken("secret", "usr_123", TokenAccess, -time.Minute)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if _, err := ParseToken("secret", token); err == nil {
		t.Error("ParseToken should reject an expired token")
	}
}

func TestParseTokenRejectsWrongSecret(t *testing.T) {
	token, err := IssueToken("secret-a", "usr_123", TokenAccess, time.Minute)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if _, err := ParseToken("secret-b", token); err == nil {
		t.Error("ParseToken should reject a token signed with a different secret")
	}
}

func TestParseTokenRejectsMalformed(t *testing.T) {
	for _, bad := range []string{"", "not-a-jwt", "a.b", "a.b.c.d"} {
		if _, err := ParseToken("secret", bad); err == nil {
			t.Errorf("ParseToken(%q) should fail", bad)
		}
	}
}

func TestAuthenticateUser(t *testing.T) {
	store := NewStore("/training/default/")
	roles := store.SeedDefaultRoles()
	var userRole *Role
	for _, r := range roles {
		if r.Name == RoleUser {
			userRole = r
		}
	}
	if userRole == nil {
		t.Fatal("seeded roles missing user role")
	}

	hash, _ := HashPassword("s3cret-password")
	if _, err := store.CreateUser("Alex", "alex@example.com", hash, userRole.ID); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	if _, err := store.AuthenticateUser("alex@example.com", "s3cret-password"); err != nil {
		t.Errorf("AuthenticateUser with correct credentials: %v", err)
	}
	if _, err := store.AuthenticateUser("alex@example.com", "wrong"); err != ErrInvalidCredentials {
		t.Errorf("AuthenticateUser wrong password error = %v, want ErrInvalidCredentials", err)
	}
	if _, err := store.AuthenticateUser("nobody@example.com", "whatever"); err != ErrInvalidCredentials {
		t.Errorf("AuthenticateUser unknown email error = %v, want ErrInvalidCredentials", err)
	}
}

func TestHashPasswordEdgeCases(t *testing.T) {
	t.Parallel()

	hash, err := HashPassword("")
	if err != nil {
		t.Fatalf("HashPassword(\"\"): %v", err)
	}
	if !VerifyPassword(hash, "") || VerifyPassword(hash, "x") {
		t.Error("empty password should only verify against itself")
	}

	// bcrypt only accepts 72 bytes; longer input must be an error, not a panic.
	assertNoPanic(t, "HashPassword(73 bytes)", func() {
		if _, err := HashPassword(strings.Repeat("a", 73)); err == nil {
			t.Error("HashPassword should reject a password longer than 72 bytes")
		}
	})
}

func TestVerifyPasswordRejectsInvalidHash(t *testing.T) {
	t.Parallel()
	for _, hash := range []string{"", "not-a-bcrypt-hash", "$2a$10$short"} {
		assertNoPanic(t, "VerifyPassword", func() {
			if VerifyPassword(hash, "anything") {
				t.Errorf("VerifyPassword(%q) = true, want false", hash)
			}
		})
	}
}

func TestIssueTokenCarriesClaims(t *testing.T) {
	t.Parallel()
	before := time.Now().Unix()
	token, err := IssueToken("secret", "usr_x", TokenRefresh, time.Hour)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if strings.Count(token, ".") != 2 {
		t.Fatalf("token %q is not three dot-separated parts", token)
	}
	claims, err := ParseToken("secret", token)
	if err != nil {
		t.Fatalf("ParseToken: %v", err)
	}
	if claims.Type != TokenRefresh || claims.Subject != "usr_x" {
		t.Errorf("claims = %+v", claims)
	}
	if claims.IssuedAt < before || claims.Expires < claims.IssuedAt+3599 {
		t.Errorf("iat/exp = %d/%d, want iat>=%d and exp≈iat+3600", claims.IssuedAt, claims.Expires, before)
	}
}

func TestParseTokenRejectsTampering(t *testing.T) {
	t.Parallel()
	token, err := IssueToken("secret", "usr_victim", TokenAccess, time.Minute)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	parts := strings.Split(token, ".")

	forgedPayload := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"usr_admin","type":"access","iat":0,"exp":9999999999}`))
	cases := map[string]string{
		"swapped payload":   parts[0] + "." + forgedPayload + "." + parts[2],
		"empty signature":   parts[0] + "." + parts[1] + ".",
		"garbage signature": parts[0] + "." + parts[1] + ".abc",
		"none algorithm":    base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." + parts[1] + ".",
	}
	for name, bad := range cases {
		if _, err := ParseToken("secret", bad); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
		}
	}
}

func TestParseTokenRejectsValidlySignedGarbage(t *testing.T) {
	t.Parallel()
	// Correctly signed, but the payload isn't base64 / isn't JSON. These reach
	// the decode steps after the signature check.
	for name, payload := range map[string]string{
		"invalid base64": "!!!",
		"invalid json":   base64.RawURLEncoding.EncodeToString([]byte("not json")),
		"missing exp":    base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"usr_1","type":"access"}`)),
	} {
		input := jwtHeader + "." + payload
		token := input + "." + sign("secret", input)
		if _, err := ParseToken("secret", token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
		}
	}
}

func TestSignIsDeterministicAndSecretBound(t *testing.T) {
	t.Parallel()
	if sign("k", "data") != sign("k", "data") {
		t.Error("sign should be deterministic")
	}
	if sign("k1", "data") == sign("k2", "data") {
		t.Error("sign should depend on the secret")
	}
	if sign("k", "data1") == sign("k", "data2") {
		t.Error("sign should depend on the input")
	}
}

func TestAuthenticateUserEdgeCases(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	email := uniqueEmail(t)
	hash, err := HashPassword("right-password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	u, err := s.CreateUser("Edge", email, hash, mustRole(t, s, RoleUser).ID)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	if _, err := s.AuthenticateUser("  "+strings.ToUpper(email)+"  ", "right-password"); err != nil {
		t.Errorf("email lookup should ignore case and surrounding spaces: %v", err)
	}
	if _, err := s.AuthenticateUser("", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("empty credentials: err = %v, want ErrInvalidCredentials", err)
	}

	active := false
	if _, err := s.UpdateUser(u.ID, UserPatch{Active: &active}); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if _, err := s.AuthenticateUser(email, "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("disabled + wrong password: err = %v, want ErrInvalidCredentials (must not reveal disabled)", err)
	}
	if _, err := s.AuthenticateUser(email, "right-password"); !errors.Is(err, ErrUserDisabled) {
		t.Errorf("disabled + right password: err = %v, want ErrUserDisabled", err)
	}
}

func TestAuthenticateUserAfterDeleteDoesNotPanic(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	// Mixed case and surrounding spaces exercise the email-key normalization
	// in CreateUser vs DeleteUser.
	email := "  Mixed." + uniqueEmail(t) + "  "
	hash, _ := HashPassword("pw-123456")
	u, err := s.CreateUser("Gone", email, hash, mustRole(t, s, RoleUser).ID)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := s.DeleteUser(u.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	assertNoPanic(t, "AuthenticateUser after delete", func() {
		if _, err := s.AuthenticateUser(email, "pw-123456"); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("deleted user login: err = %v, want ErrInvalidCredentials", err)
		}
	})
}
