package fieldcrypto

import "github.com/tyeca/arzthelfer/internal/platform/env"

// FromEnv loads the keyring from
//
//	FIELD_ENCRYPTION_KEYS        "k1:base64key[,k0:oldkey]"  (secret, or *_FILE)
//	FIELD_ENCRYPTION_ACTIVE_KEY  id of the key for new data   (default: k1)
//	BLIND_INDEX_KEY              base64, >= 32 bytes           (secret, or *_FILE)
//
// Generate keys with: openssl rand -base64 32
func FromEnv(r *env.Reader) *Keyring {
	keys := r.RequiredSecret("FIELD_ENCRYPTION_KEYS")
	active := r.String("FIELD_ENCRYPTION_ACTIVE_KEY", "k1")
	index := r.RequiredSecret("BLIND_INDEX_KEY")
	if keys == "" || index == "" {
		return nil
	}
	k, err := ParseKeyring(keys, active, index)
	if err != nil {
		r.Fail("%v", err)
		return nil
	}
	return k
}
