package fieldcrypto

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
)

func key() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

func TestRoundTripAndContextBinding(t *testing.T) {
	idx := key()
	k, err := ParseKeyring("v1:"+key(), "v1", idx)
	if err != nil {
		t.Fatal(err)
	}
	aad := []byte("tenant-a/patients.phone")
	ct, err := k.Encrypt([]byte("+491701234567"), aad)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, []byte("1701234567")) {
		t.Fatal("plaintext visible in ciphertext")
	}
	pt, err := k.Decrypt(ct, aad)
	if err != nil || string(pt) != "+491701234567" {
		t.Fatalf("decrypt: %q, %v", pt, err)
	}
	if _, err := k.Decrypt(ct, []byte("tenant-b/patients.phone")); !errors.Is(err, ErrDecrypt) {
		t.Errorf("ciphertext moved to another tenant must not decrypt, got %v", err)
	}
	ct[len(ct)-1] ^= 1
	if _, err := k.Decrypt(ct, aad); !errors.Is(err, ErrDecrypt) {
		t.Errorf("tampered ciphertext must not decrypt, got %v", err)
	}
}

func TestKeyRotation(t *testing.T) {
	k1, k2, idx := key(), key(), key()
	old, _ := ParseKeyring("v1:"+k1, "v1", idx)
	ct, _ := old.Encrypt([]byte("Max Mustermann"), nil)

	rotated, err := ParseKeyring("v1:"+k1+",v2:"+k2, "v2", idx)
	if err != nil {
		t.Fatal(err)
	}
	if pt, err := rotated.Decrypt(ct, nil); err != nil || string(pt) != "Max Mustermann" {
		t.Fatalf("old data unreadable after rotation: %v", err)
	}
	ct2, _ := rotated.Encrypt([]byte("x"), nil)
	if id, _ := KeyID(ct2); id != "v2" {
		t.Errorf("new data written with %q, want v2", id)
	}
	if _, err := old.Decrypt(ct2, nil); !errors.Is(err, ErrUnknownKey) {
		t.Errorf("got %v, want ErrUnknownKey", err)
	}
}

func TestBlindIndex(t *testing.T) {
	k, _ := ParseKeyring("v1:"+key(), "v1", key())
	a := k.BlindIndex("tenant-a", "phone", "+491701234567")
	if !bytes.Equal(a, k.BlindIndex("tenant-a", "phone", "+491701234567")) {
		t.Error("blind index not deterministic")
	}
	if bytes.Equal(a, k.BlindIndex("tenant-b", "phone", "+491701234567")) {
		t.Error("blind index must differ between tenants")
	}
}

func TestParseKeyringRejectsBadKeys(t *testing.T) {
	for _, c := range []struct{ keys, active, idx string }{
		{"v1:short", "v1", key()},
		{"v1:" + key(), "v2", key()},
		{"v1:" + key(), "v1", "c2hvcnQ="},
		{"nocolon", "v1", key()},
	} {
		if _, err := ParseKeyring(c.keys, c.active, c.idx); err == nil {
			t.Errorf("ParseKeyring(%q, %q) accepted bad input", c.keys, c.active)
		}
	}
}
