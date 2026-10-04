package config

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// clearEnv blanks every variable Load reads, so the machine running the
// tests can't change the result. t.Setenv restores them afterwards. Tests
// using it can't run in parallel.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"PORT", "ADDR", "LOG_DIR", "DATA_DIR", "MODEL_PROVIDER", "MODEL_NAME",
		"MODEL_RUNTIME_URL", "MODEL_EMBEDDING_NAME", "WHISDOM_JWT_SECRET"} {
		t.Setenv(k, "")
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	clearEnv(t)
	for _, path := range []string{filepath.Join(t.TempDir(), "absent.json"), ""} {
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q): %v", path, err)
		}
		if cfg.Addr != ":8080" || cfg.LogDir != "log" || cfg.DataDir != "data" ||
			cfg.TrainingMaterialPath != "/training/company-default/" || cfg.Model.Provider != "stub" ||
			cfg.AccessTokenTTL != defaultAccessTokenTTL || cfg.RefreshTokenTTL != defaultRefreshTokenTTL ||
			cfg.JWTSecret != "" {
			t.Errorf("Load(%q) defaults = %+v", path, cfg)
		}
	}
}

func TestLoadFileOverridesDefaults(t *testing.T) {
	clearEnv(t)
	path := writeConfig(t, `{"addr":":9000","log_dir":"/l","data_dir":"/d","training_material_path":"/t/",
		"model":{"provider":"ollama","name":"gemma4","embedding_model":"e","runtime_url":"http://x","temperature":0.7}}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != ":9000" || cfg.LogDir != "/l" || cfg.DataDir != "/d" || cfg.TrainingMaterialPath != "/t/" ||
		cfg.Model.Provider != "ollama" || cfg.Model.Name != "gemma4" || cfg.Model.EmbeddingModel != "e" ||
		cfg.Model.RuntimeURL != "http://x" || cfg.Model.Temperature != 0.7 {
		t.Errorf("cfg = %+v", cfg)
	}
	// Fields the file doesn't mention keep their defaults.
	if cfg.AccessTokenTTL != defaultAccessTokenTTL {
		t.Error("TTL default lost")
	}
}

func TestLoadPartialFileKeepsOtherDefaults(t *testing.T) {
	clearEnv(t)
	cfg, err := Load(writeConfig(t, `{"addr":":7000"}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":7000" || cfg.DataDir != "data" || cfg.Model.EmbeddingModel != "nomic-embed-text" {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestLoadRejectsInvalidFiles(t *testing.T) {
	clearEnv(t)
	cases := map[string]string{
		"not json":      "{not json",
		"wrong type":    `{"addr": 8080}`,
		"wrong nesting": `{"model": "ollama"}`,
		"empty file":    "",
	}
	for name, content := range cases {
		if _, err := Load(writeConfig(t, content)); err == nil {
			t.Errorf("%s: Load should fail", name)
		}
	}
	if _, err := Load(t.TempDir()); err == nil {
		t.Error("Load of a directory should fail")
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	clearEnv(t)
	t.Setenv("PORT", "1234")
	t.Setenv("LOG_DIR", "/env/log")
	t.Setenv("DATA_DIR", "/env/data")
	t.Setenv("MODEL_PROVIDER", "ollama")
	t.Setenv("MODEL_NAME", "env-model")
	t.Setenv("MODEL_RUNTIME_URL", "http://env")
	t.Setenv("MODEL_EMBEDDING_NAME", "env-embed")
	t.Setenv("WHISDOM_JWT_SECRET", "env-secret")

	cfg, err := Load(writeConfig(t, `{"addr":":9000","model":{"name":"file-model"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":1234" || cfg.LogDir != "/env/log" || cfg.DataDir != "/env/data" ||
		cfg.Model.Provider != "ollama" || cfg.Model.Name != "env-model" || cfg.Model.RuntimeURL != "http://env" ||
		cfg.Model.EmbeddingModel != "env-embed" || cfg.JWTSecret != "env-secret" {
		t.Errorf("env overrides not applied: %+v", cfg)
	}

	// ADDR wins over PORT when both are set.
	t.Setenv("ADDR", "127.0.0.1:5555")
	cfg, _ = Load("")
	if cfg.Addr != "127.0.0.1:5555" {
		t.Errorf("Addr = %q, want ADDR to win", cfg.Addr)
	}
}

func TestEnsureJWTSecret(t *testing.T) {
	t.Parallel()
	cfg := &Config{JWTSecret: "preset"}
	generated, err := cfg.EnsureJWTSecret()
	if err != nil || generated || cfg.JWTSecret != "preset" {
		t.Errorf("preset secret: generated=%v err=%v secret=%q", generated, err, cfg.JWTSecret)
	}

	a, b := &Config{}, &Config{}
	if g, err := a.EnsureJWTSecret(); err != nil || !g {
		t.Fatalf("empty secret: generated=%v err=%v", g, err)
	}
	b.EnsureJWTSecret()
	if raw, err := hex.DecodeString(a.JWTSecret); err != nil || len(raw) != 32 {
		t.Errorf("secret %q is not 32 hex-encoded bytes", a.JWTSecret)
	}
	if a.JWTSecret == b.JWTSecret {
		t.Error("two generated secrets should differ")
	}
	if g, _ := a.EnsureJWTSecret(); g {
		t.Error("second call should keep the generated secret")
	}
}
