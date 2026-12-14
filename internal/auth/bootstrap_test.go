package auth

import (
	"errors"
	"testing"

	"github.com/rajraku/ari-deck/internal/config"
)

func TestBootstrap(t *testing.T) {
	cfg := config.Admin{User: "admin", Password: "x"} // any non-empty password is accepted

	if a, err := Bootstrap(cfg, true); a != nil || err != nil {
		t.Fatalf("existing users: got %+v, %v; .env must be ignored", a, err)
	}
	a, err := Bootstrap(cfg, false)
	if err != nil || a.User != "admin" || a.Password != "x" {
		t.Fatalf("first start: got %+v, %v", a, err)
	}
	if !a.MustChangePassword {
		t.Fatal("the .env admin must change the password at first sign-in")
	}
	if a, err := Bootstrap(config.Admin{User: "admin"}, false); a != nil || !errors.Is(err, ErrNoAdminPassword) {
		t.Fatalf("missing password: got %+v, %v", a, err)
	}
}
