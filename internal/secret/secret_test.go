package secret

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGeneratesOnceThenReuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "secret.key")

	k1, src, err := Load("", path)
	if err != nil || src != GeneratedFile {
		t.Fatalf("first load: %v, %v", src, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("key file mode = %v, want 0600", info.Mode().Perm())
	}

	k2, src, err := Load("", path)
	if err != nil || src != FromFile {
		t.Fatalf("second load: %v, %v", src, err)
	}
	if k1 != k2 {
		t.Fatal("key changed between starts")
	}
}

func TestEnvWinsAndMustBeLongEnough(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.key")
	if _, _, err := Load("short", path); err == nil {
		t.Fatal("expected an error for a short key")
	}
	k, src, err := Load("a-key-from-the-environment", path)
	if err != nil || src != FromEnv {
		t.Fatalf("env key: %v, %v", src, err)
	}
	if k == (Key{}) {
		t.Fatal("empty key")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("no file should be written when the key comes from the environment")
	}
}

func TestDeriveIsStableAndDistinct(t *testing.T) {
	a1, err := derive("a-key-from-the-environment")
	if err != nil {
		t.Fatal(err)
	}
	a2, _ := derive("a-key-from-the-environment")
	b, _ := derive("another-key-from-the-env")
	if a1 != a2 {
		t.Fatal("the same text gave two keys")
	}
	if a1 == b {
		t.Fatal("different texts gave the same key")
	}
}
