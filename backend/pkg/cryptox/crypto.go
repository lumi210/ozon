package cryptox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
)

type Vault struct {
	aead  cipher.AEAD
	KeyID string
}

func New(key []byte) (*Vault, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(key)
	return &Vault{aead: aead, KeyID: hex.EncodeToString(hash[:8])}, nil
}
func (v *Vault) Encrypt(plain string, aad string) ([]byte, error) {
	nonce := make([]byte, v.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return append([]byte(v.KeyID+":"), v.aead.Seal(nonce, nonce, []byte(plain), []byte(aad))...), nil
}
func (v *Vault) Decrypt(data []byte, aad string) (string, error) {
	prefix := v.KeyID + ":"
	if len(data) < len(prefix)+v.aead.NonceSize() || string(data[:len(prefix)]) != prefix {
		return "", fmt.Errorf("credential key version mismatch")
	}
	data = data[len(prefix):]
	plain, err := v.aead.Open(nil, data[:v.aead.NonceSize()], data[v.aead.NonceSize():], []byte(aad))
	return string(plain), err
}
func Random(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func Hash(s string) string { b := sha256.Sum256([]byte(s)); return hex.EncodeToString(b[:]) }
func Mask(s string) string {
	if len(s) < 12 {
		return "****"
	}
	return s[:4] + "****" + s[len(s)-4:]
}
