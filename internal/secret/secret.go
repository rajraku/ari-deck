// Package secret provides the key AriDeck uses to encrypt passwords it
// saves, such as the ARI password entered on the Settings screen.
//
// The key comes from ARIDECK_SECRET_KEY when it is set. Otherwise AriDeck
// keeps a random key in a file in its data directory, creating it on first
// start. Losing that file means saved passwords must be entered again, so
// back it up with the database.
package secret

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// minLen is the shortest secret key AriDeck accepts from the environment.
const minLen = 16

// Key is 32 bytes of key material, ready for AES-256-GCM.
type Key [32]byte

// Source says where the key came from, for the startup log.
type Source string

const (
	FromEnv       Source = "environment"
	FromFile      Source = "file"
	GeneratedFile Source = "generated"
)

// Load returns the key from envValue when it is not empty; otherwise it
// reads the key file at path, creating the file (and its folder) with a new
// random key if it does not exist yet. The file is written with mode 0600.
func Load(envValue, path string) (Key, Source, error) {
	if envValue != "" {
		if len(envValue) < minLen {
			return Key{}, "", fmt.Errorf("ARIDECK_SECRET_KEY must be at least %d characters", minLen)
		}
		return loaded(envValue, FromEnv)
	}

	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		text := strings.TrimSpace(string(raw))
		if len(text) < minLen {
			return Key{}, "", fmt.Errorf("secret key file %s is too short", path)
		}
		return loaded(text, FromFile)
	case !errors.Is(err, fs.ErrNotExist):
		return Key{}, "", fmt.Errorf("read secret key: %w", err)
	}

	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return Key{}, "", fmt.Errorf("generate secret key: %w", err)
	}
	text := hex.EncodeToString(b[:])
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return Key{}, "", fmt.Errorf("create data folder: %w", err)
	}
	// O_EXCL: never overwrite a key another process wrote meanwhile.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Key{}, "", fmt.Errorf("write secret key: %w", err)
	}
	if _, err := f.WriteString(text + "\n"); err != nil {
		f.Close()
		return Key{}, "", fmt.Errorf("write secret key: %w", err)
	}
	if err := f.Close(); err != nil {
		return Key{}, "", fmt.Errorf("write secret key: %w", err)
	}
	return loaded(text, GeneratedFile)
}

// kdfSalt and kdfIterations stretch the text key with PBKDF2-HMAC-SHA256:
// ARIDECK_SECRET_KEY may be a passphrase, so a plain hash is not enough.
// The salt is fixed because a key from the environment has nowhere to keep
// one; it still keeps AriDeck's keys apart from other uses of the same text.
const (
	kdfSalt       = "arideck/secret-key/v1"
	kdfIterations = 600_000
)

// derive turns any text key into 32 bytes of key material.
func derive(text string) (Key, error) {
	b, err := pbkdf2.Key(sha256.New, text, []byte(kdfSalt), kdfIterations, len(Key{}))
	if err != nil {
		return Key{}, fmt.Errorf("derive secret key: %w", err)
	}
	return Key(b), nil
}

// loaded derives the key from text and reports where it came from.
func loaded(text string, src Source) (Key, Source, error) {
	k, err := derive(text)
	if err != nil {
		return Key{}, "", err
	}
	return k, src, nil
}
