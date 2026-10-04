package main

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/whisdom/server/ai"
	"github.com/whisdom/server/config"
	"github.com/whisdom/server/logs"
	"github.com/whisdom/server/system"
)

func newMainTestDeps(t *testing.T) (*system.Store, *logs.Service) {
	t.Helper()
	logSvc, err := logs.NewService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { logSvc.Close() })
	store := system.NewStore("/training/test/")
	store.SeedDefaultRoles()
	return store, logSvc
}

// These tests use t.Setenv, so they can't run in parallel.

func TestSeedAdministratorFromEnv(t *testing.T) {
	store, logSvc := newMainTestDeps(t)
	email := system.NewID("admin") + "@unit.test"
	t.Setenv("WHISDOM_ADMIN_EMAIL", email)
	t.Setenv("WHISDOM_ADMIN_PASSWORD", "pinned-password")

	if err := seedAdministrator(store, logSvc); err != nil {
		t.Fatalf("seedAdministrator: %v", err)
	}
	u, err := store.AuthenticateUser(email, "pinned-password")
	if err != nil {
		t.Fatalf("seeded admin can't log in: %v", err)
	}
	au, _ := store.ResolveAuthUser(u)
	if au.Role != system.RoleAdministrator {
		t.Errorf("seeded role = %q", au.Role)
	}
}

func TestSeedAdministratorDefaults(t *testing.T) {
	store, logSvc := newMainTestDeps(t)
	t.Setenv("WHISDOM_ADMIN_EMAIL", "")
	t.Setenv("WHISDOM_ADMIN_PASSWORD", "")
	if err := seedAdministrator(store, logSvc); err != nil {
		t.Fatalf("seedAdministrator: %v", err)
	}
	if _, err := store.GetUserByEmail("admin@whisdom.local"); err != nil {
		t.Errorf("default admin email not created: %v", err)
	}
}

func TestSeedAdministratorRejectsInvalidState(t *testing.T) {
	_, logSvc := newMainTestDeps(t)
	t.Setenv("WHISDOM_ADMIN_EMAIL", system.NewID("admin")+"@unit.test")
	t.Setenv("WHISDOM_ADMIN_PASSWORD", "pinned-password")

	noRoles := system.NewStore("/t/")
	if err := seedAdministrator(noRoles, logSvc); err == nil {
		t.Error("seeding without roles should fail")
	}

	store, _ := newMainTestDeps(t)
	if err := seedAdministrator(store, logSvc); err != nil {
		t.Fatal(err)
	}
	if err := seedAdministrator(store, logSvc); err == nil {
		t.Error("seeding the same admin twice should fail")
	}

	t.Setenv("WHISDOM_ADMIN_PASSWORD", strings.Repeat("p", 73))
	if err := seedAdministrator(store, logSvc); err == nil {
		t.Error("a password over 72 bytes should fail")
	}
}

func TestRandomPassword(t *testing.T) {
	t.Parallel()
	a, err := randomPassword()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := randomPassword()
	if raw, err := base64.RawURLEncoding.DecodeString(a); err != nil || len(raw) != 16 {
		t.Errorf("password %q is not 16 random bytes", a)
	}
	if a == b {
		t.Error("two generated passwords should differ")
	}
}

func TestNewModelServiceAndEmbedder(t *testing.T) {
	t.Parallel()
	cases := []struct {
		provider   string
		wantOllama bool
	}{
		{"", false},
		{"stub", false},
		{" STUB ", false},
		{"ollama", true},
		{"Ollama", true},
		{"openai", false},
	}
	for _, tc := range cases {
		cfg := &config.Config{Model: config.ModelConfig{Provider: tc.provider}}
		_, isOllamaModel := newModelService(cfg).(*ai.OllamaModel)
		_, isOllamaEmbedder := newEmbedder(cfg).(*ai.OllamaEmbedder)
		if isOllamaModel != tc.wantOllama || isOllamaEmbedder != tc.wantOllama {
			t.Errorf("provider %q: ollama model=%v embedder=%v, want %v", tc.provider, isOllamaModel, isOllamaEmbedder, tc.wantOllama)
		}
	}
}
