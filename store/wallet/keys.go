package wallet

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	"github.com/fox-one/mixin-sdk-go/v3"
	"github.com/fox-one/mixin-sdk-go/v3/mixinnet"
	"github.com/spf13/viper"
)

// ProvideKeys returns the keys protecting the PIN and spend key of sub wallets.
// The first key encrypts, all keys are tried in order when decrypting.
//
// If the encryption section is configured, its key comes first and the key
// derived from the dapp keystore is only used as a fallback for reading.
func ProvideKeys(v *viper.Viper, dapp *mixin.Keystore) ([][]byte, error) {
	dappKey, err := deriveKey(dapp)
	if err != nil {
		return nil, err
	}

	fields := []string{"encryption.client_id", "encryption.session_id", "encryption.private_key"}

	var missing []string
	for _, field := range fields {
		if v.GetString(field) == "" {
			missing = append(missing, field)
		}
	}

	if len(missing) == len(fields) {
		return [][]byte{dappKey}, nil
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("incomplete encryption config, missing: %s", strings.Join(missing, ", "))
	}

	key, err := deriveKey(&mixin.Keystore{
		ClientID:   v.GetString("encryption.client_id"),
		SessionID:  v.GetString("encryption.session_id"),
		PrivateKey: v.GetString("encryption.private_key"),
	})
	if err != nil {
		return nil, err
	}

	return [][]byte{key, dappKey}, nil
}

// deriveKey must never change, otherwise existing wallets can't be decrypted.
func deriveKey(keystore *mixin.Keystore) ([]byte, error) {
	h := sha256.New()
	io.WriteString(h, keystore.ClientID)
	io.WriteString(h, keystore.SessionID)

	if keystore.PrivateKey != "" {
		io.WriteString(h, keystore.PrivateKey)
	} else if keystore.SessionPrivateKey != "" {
		io.WriteString(h, keystore.SessionPrivateKey)
	}

	seed := hex.EncodeToString(h.Sum(nil))
	key, err := mixinnet.KeyFromSeed(seed)
	if err != nil {
		return nil, err
	}

	return key[:], nil
}
