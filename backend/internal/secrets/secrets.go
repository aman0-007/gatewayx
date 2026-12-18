// Package secrets encrypts per-route upstream secrets with AES-256-GCM.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
)

type Box struct{ aead cipher.AEAD }

func New(key []byte) (*Box, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	return &Box{aead: g}, nil
}

// Seal returns nonce||ciphertext.
func (b *Box) Seal(plain []byte) ([]byte, error) {
	n := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(n); err != nil {
		return nil, err
	}
	return b.aead.Seal(n, n, plain, nil), nil
}

func (b *Box) Open(data []byte) ([]byte, error) {
	ns := b.aead.NonceSize()
	if len(data) < ns+b.aead.Overhead() {
		return nil, errors.New("ciphertext too short")
	}
	return b.aead.Open(nil, data[:ns], data[ns:], nil)
}

// NewSecret returns a random URL-safe secret (32 bytes of entropy).
func NewSecret() (string, error) {
	r := make([]byte, 32)
	if _, err := rand.Read(r); err != nil {
		return "", err
	}
	return "gwx_up_" + base64.RawURLEncoding.EncodeToString(r), nil
}
