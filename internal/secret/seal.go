package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
)

// ErrOpen means a saved value can't be decrypted: the key changed or the
// value was damaged.
var ErrOpen = errors.New("cannot decrypt: the secret key changed or the saved value is damaged")

// Seal encrypts text with AES-256-GCM and returns it as base64. The label
// names what the value is for; Open needs the same one.
func (k Key) Seal(text, label string) (string, error) {
	gcm, err := k.gcm()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(text), []byte(label))), nil
}

// Open decrypts a value made by Seal.
func (k Key) Open(sealed, label string) (string, error) {
	gcm, err := k.gcm()
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < gcm.NonceSize() {
		return "", ErrOpen
	}
	text, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], []byte(label))
	if err != nil {
		return "", ErrOpen
	}
	return string(text), nil
}

func (k Key) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
