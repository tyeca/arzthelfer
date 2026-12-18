// Package fieldcrypto encrypts sensitive database fields (patient names,
// phone numbers, call summaries, transcripts) in the application, so that a
// database dump, backup or replica leak does not expose patient data
// (DSGVO Art. 32, Art. 9 health data, §203 StGB).
//
// Cipher: AES-256-GCM with a random 96-bit nonce per value. Each value is
// bound to its context through additional authenticated data (for example
// tenant ID + column name), so ciphertext copied into another practice's
// row or another column fails to decrypt.
//
// Keys are versioned: new data is written with the active key, old data stays
// readable with older keys until it is re-encrypted. In production the key
// material should come from a KMS / secret manager (FIELD_ENCRYPTION_KEYS_FILE).
//
// Blind indexes (HMAC-SHA256 with a separate key) allow exact-match lookups,
// e.g. "is this phone number already a patient of this practice", without
// storing the value in clear text.
package fieldcrypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const formatV1 byte = 1

var (
	ErrDecrypt    = errors.New("fieldcrypto: cannot decrypt value")
	ErrUnknownKey = errors.New("fieldcrypto: unknown key id")
)

// Keyring holds the encryption keys and the blind-index key.
type Keyring struct {
	active   string
	aeads    map[string]cipher.AEAD
	indexKey []byte
}

// ParseKeyring parses keys in the form "id1:base64key,id2:base64key"
// (each key 32 random bytes, e.g. `openssl rand -base64 32`), the id of the
// key used for new data, and a base64 blind-index key (32 bytes).
func ParseKeyring(keys, activeID, indexKey string) (*Keyring, error) {
	k := &Keyring{active: activeID, aeads: map[string]cipher.AEAD{}}
	for _, item := range strings.Split(keys, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		id, b64, ok := strings.Cut(item, ":")
		if !ok || id == "" || len(id) > 32 {
			return nil, errors.New("fieldcrypto: keys must look like id:base64key")
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("fieldcrypto: key %q must be 32 bytes, base64-encoded", id)
		}
		block, err := aes.NewCipher(raw)
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		k.aeads[id] = aead
	}
	if _, ok := k.aeads[activeID]; !ok {
		return nil, fmt.Errorf("fieldcrypto: active key %q is not in the keyring", activeID)
	}
	idx, err := base64.StdEncoding.DecodeString(strings.TrimSpace(indexKey))
	if err != nil || len(idx) < 32 {
		return nil, errors.New("fieldcrypto: blind index key must be at least 32 bytes, base64-encoded")
	}
	k.indexKey = idx
	return k, nil
}

// Encrypt seals plaintext with the active key. aad must be the same on
// decryption (use e.g. tenantID + "/patients.phone").
func (k *Keyring) Encrypt(plaintext, aad []byte) ([]byte, error) {
	aead := k.aeads[k.active]
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, 2+len(k.active)+len(nonce)+len(plaintext)+aead.Overhead())
	out = append(out, formatV1, byte(len(k.active))) //nolint:gosec // key ids are limited to 32 bytes in ParseKeyring
	out = append(out, k.active...)
	out = append(out, nonce...)
	return aead.Seal(out, nonce, plaintext, aad), nil
}

// Decrypt opens a value produced by Encrypt with any key in the ring.
func (k *Keyring) Decrypt(ciphertext, aad []byte) ([]byte, error) {
	if len(ciphertext) < 2 || ciphertext[0] != formatV1 {
		return nil, ErrDecrypt
	}
	idLen := int(ciphertext[1])
	if len(ciphertext) < 2+idLen {
		return nil, ErrDecrypt
	}
	aead, ok := k.aeads[string(ciphertext[2:2+idLen])]
	if !ok {
		return nil, ErrUnknownKey
	}
	rest := ciphertext[2+idLen:]
	if len(rest) < aead.NonceSize()+aead.Overhead() {
		return nil, ErrDecrypt
	}
	pt, err := aead.Open(nil, rest[:aead.NonceSize()], rest[aead.NonceSize():], aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

// KeyID returns the id of the key a value was encrypted with (for re-encryption jobs).
func KeyID(ciphertext []byte) (string, bool) {
	if len(ciphertext) < 2 || ciphertext[0] != formatV1 || len(ciphertext) < 2+int(ciphertext[1]) {
		return "", false
	}
	return string(ciphertext[2 : 2+int(ciphertext[1])]), true
}

// ActiveKeyID is the key used for new data.
func (k *Keyring) ActiveKeyID() string { return k.active }

// BlindIndex returns a deterministic HMAC of value, scoped to a tenant and a
// purpose, so equal values in different practices or columns never match.
func (k *Keyring) BlindIndex(tenantID, purpose, value string) []byte {
	m := hmac.New(sha256.New, k.indexKey)
	for _, part := range []string{tenantID, purpose, value} {
		m.Write([]byte(part))
		m.Write([]byte{0})
	}
	return m.Sum(nil)
}

// SealString encrypts a text value of a tenant-owned column. The AAD binds
// it to the tenant and the column ("patients.full_name"), so a value copied
// into another practice's row or another column does not decrypt.
// An empty string is stored as NULL (nil).
func (k *Keyring) SealString(tenantID, column, value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	return k.Encrypt([]byte(value), aad(tenantID, column))
}

// OpenString decrypts a value written by SealString. NULL (nil) gives "".
func (k *Keyring) OpenString(tenantID, column string, ciphertext []byte) (string, error) {
	if len(ciphertext) == 0 {
		return "", nil
	}
	pt, err := k.Decrypt(ciphertext, aad(tenantID, column))
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

func aad(tenantID, column string) []byte { return []byte(tenantID + "/" + column) }
