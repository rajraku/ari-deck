package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaultsAreLocalOnly(t *testing.T) {
	cfg, err := Load("", env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(cfg.Listen, "127.0.0.1:") {
		t.Fatalf("default listen should be localhost, got %q", cfg.Listen)
	}
	if cfg.ARI.App != "arideck" {
		t.Fatalf("default app = %q", cfg.ARI.App)
	}
}

func TestStartsWithoutAsterisk(t *testing.T) {
	cfg, err := Load("", env(map[string]string{"ARIDECK_ADMIN_PASSWORD": "pw"}))
	if err != nil {
		t.Fatalf("only the admin password set: %v", err)
	}
	if cfg.ARI.Configured() {
		t.Fatalf("no ARI URL should mean not configured, got %q", cfg.ARI.URL)
	}
	if got := cfg.StorePath(); got != filepath.Join("data", "arideck.db") {
		t.Errorf("StorePath = %q", got)
	}
	if got := cfg.SecretKeyPath(); got != filepath.Join("data", "secret.key") {
		t.Errorf("SecretKeyPath = %q", got)
	}
}

func TestSecretKeyNotReadFromYAML(t *testing.T) {
	yml := filepath.Join(t.TempDir(), "arideck.yaml")
	if err := os.WriteFile(yml, []byte("secret_key: oops\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(yml, env(nil)); err == nil {
		t.Fatal("expected an error for a secret key in YAML")
	}
}

func TestYAMLThenEnv(t *testing.T) {
	dir := t.TempDir()
	pass := filepath.Join(dir, "ari.pass")
	if err := os.WriteFile(pass, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	yml := filepath.Join(dir, "arideck.yaml")
	body := "listen: 0.0.0.0:9000\nari:\n  url: http://pbx:8088/ari\n  password_file: " + pass + "\n"
	if err := os.WriteFile(yml, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(yml, env(map[string]string{"ARIDECK_LISTEN": "127.0.0.1:9100"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:9100" {
		t.Errorf("env should win over YAML, got %q", cfg.Listen)
	}
	if cfg.ARI.URL != "http://pbx:8088/ari" {
		t.Errorf("ari.url = %q", cfg.ARI.URL)
	}
	if cfg.ARI.Password != "from-file" {
		t.Errorf("password from file = %q", cfg.ARI.Password)
	}
}

func TestPasswordIsNotReadFromYAML(t *testing.T) {
	yml := filepath.Join(t.TempDir(), "arideck.yaml")
	if err := os.WriteFile(yml, []byte("ari:\n  password: oops\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(yml, env(nil)); err == nil {
		t.Fatal("expected an error for a password in YAML")
	}
}

func TestValidate(t *testing.T) {
	_, err := Load("", env(map[string]string{"ARIDECK_ARI_URL": "pbx:8088"}))
	if err == nil {
		t.Fatal("expected invalid URL error")
	}
	_, err = Load("", env(map[string]string{"ARIDECK_TLS_CERT_FILE": "cert.pem"}))
	if err == nil {
		t.Fatal("expected cert without key error")
	}
}

func TestBootstrapAdminFromEnv(t *testing.T) {
	cfg, err := Load("", env(map[string]string{
		"ARIDECK_ADMIN_USER":     "raj",
		"ARIDECK_ADMIN_PASSWORD": "a-long-enough-secret",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Admin.User != "raj" || cfg.Admin.Password != "a-long-enough-secret" {
		t.Fatalf("admin = %+v", cfg.Admin)
	}
	if !cfg.Users.Enabled {
		t.Fatal("users.enabled should default to true")
	}
}

func TestLoadDotEnvDoesNotOverrideRealEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	body := "# comment\nARIDECK_TEST_A=\"from file\"\nexport ARIDECK_TEST_B=file\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARIDECK_TEST_B", "real")
	t.Setenv("ARIDECK_TEST_A", "")
	os.Unsetenv("ARIDECK_TEST_A")

	if err := LoadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("ARIDECK_TEST_A"); got != "from file" {
		t.Errorf("A = %q", got)
	}
	if got := os.Getenv("ARIDECK_TEST_B"); got != "real" {
		t.Errorf("B = %q, real env should win", got)
	}
	if err := LoadDotEnv(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Errorf("missing file should be fine: %v", err)
	}
}
