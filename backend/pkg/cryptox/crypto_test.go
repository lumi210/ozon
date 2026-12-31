package cryptox

import (
	"bytes"
	"testing"
)

func TestCredentialBoundToShopAndField(t *testing.T) {
	vault, _ := New(bytes.Repeat([]byte{7}, 32))
	a, err := vault.Encrypt("private", "shop:1:api_key")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := vault.Encrypt("private", "shop:1:api_key")
	if bytes.Equal(a, b) || bytes.Contains(a, []byte("private")) {
		t.Fatal("nonce reuse or plaintext exposure")
	}
	if value, err := vault.Decrypt(a, "shop:1:api_key"); err != nil || value != "private" {
		t.Fatal(value, err)
	}
	for _, aad := range []string{"shop:2:api_key", "shop:1:cookie"} {
		if _, err := vault.Decrypt(a, aad); err == nil {
			t.Fatal("ciphertext transplant accepted")
		}
	}
	a[len(a)-1] ^= 1
	if _, err := vault.Decrypt(a, "shop:1:api_key"); err == nil {
		t.Fatal("tamper accepted")
	}
	other, _ := New(bytes.Repeat([]byte{8}, 32))
	if _, err := other.Decrypt(b, "shop:1:api_key"); err == nil {
		t.Fatal("wrong key accepted")
	}
}
