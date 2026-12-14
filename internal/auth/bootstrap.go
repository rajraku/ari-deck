package auth

import (
	"errors"

	"github.com/rajraku/ari-deck/internal/config"
)

// ErrNoAdminPassword is returned when there are no users yet and no
// bootstrap password. AriDeck still starts; it logs this so the operator
// knows how to add the first admin.
var ErrNoAdminPassword = errors.New("no users yet and ARIDECK_ADMIN_PASSWORD is empty: set it in .env and restart to create the first admin")

// FirstAdmin is the account to create on first start.
type FirstAdmin struct {
	User     string
	Password string
	// MustChangePassword forces a new password at first sign-in, so the
	// .env password only gets the admin in once.
	MustChangePassword bool
}

// Bootstrap decides whether to create the first admin.
//
//   - Users already exist: return nil. The .env values are ignored from
//     then on, so editing .env never silently resets an account.
//   - No users and ARIDECK_ADMIN_PASSWORD set: create that admin, who must
//     choose a new password at first sign-in. There are no length or
//     strength rules, for either password; AriDeck runs on the operator's own
//     network and the choice is theirs.
//   - No users and no password: return ErrNoAdminPassword for the caller
//     to log. AriDeck starts anyway.
//
// v0.1 work: the caller hashes Password with argon2id and saves the user
// with the admin role. Every other user is managed in the web UI, unless
// users.enabled is false, in which case this admin is the only account.
func Bootstrap(cfg config.Admin, haveUsers bool) (*FirstAdmin, error) {
	if haveUsers {
		return nil, nil
	}
	if cfg.Password == "" {
		return nil, ErrNoAdminPassword
	}
	return &FirstAdmin{User: cfg.User, Password: cfg.Password, MustChangePassword: true}, nil
}
