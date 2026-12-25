// Package secret encrypts the few secrets that must be stored in the database:
// initial passwords and the passwords of the LDAP and SMTP accounts.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

// KeySize is the length of the key in bytes (AES-256).
const KeySize = 32

// Box encrypts and decrypts with one key.
type Box struct{ aead cipher.AEAD }

// NewBox creates a Box from a key in Base64.
func NewBox(key string) (*Box, error) {
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != KeySize {
		return nil, fmt.Errorf("secret_key muss aus %d Bytes in Base64 bestehen", KeySize)
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	return &Box{aead}, err
}

// NewKey returns a random key in Base64.
func NewKey() string {
	raw := make([]byte, KeySize)
	_, _ = rand.Read(raw) // never fails, see the documentation of crypto/rand
	return base64.StdEncoding.EncodeToString(raw)
}

// Encrypt returns the encrypted text in Base64. An empty text stays empty.
func (b *Box) Encrypt(text string) string {
	if text == "" {
		return ""
	}
	nonce := make([]byte, b.aead.NonceSize())
	_, _ = rand.Read(nonce)
	return base64.StdEncoding.EncodeToString(b.aead.Seal(nonce, nonce, []byte(text), nil))
}

// Decrypt reverses Encrypt.
func (b *Box) Decrypt(text string) (string, error) {
	if text == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", errors.New("gespeichertes Geheimnis ist beschädigt")
	}
	plain, err := b.aead.Open(nil, raw[:b.aead.NonceSize()], raw[b.aead.NonceSize():], nil)
	if err != nil {
		return "", errors.New("gespeichertes Geheimnis passt nicht zum secret_key der Konfiguration")
	}
	return string(plain), nil
}
