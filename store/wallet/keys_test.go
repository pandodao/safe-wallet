package wallet

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/fox-one/mixin-sdk-go/v3"
	"github.com/pandodao/safe-wallet/core"
	"github.com/spf13/viper"
	"github.com/tsenart/nap"
)

// Keys computed by provideEncryptKey before the encryption section was introduced.
const (
	oldKeyHex         = "8738f5d8ec3dcc2f715bfa545b174f32454059201967ef574b7be661aa5bdd02"
	dappKeyHex        = "341ddc78df0f883f0966f3006be226457a1635eb76eab2836c4b3ef68cda5908"
	dappSessionKeyHex = "d7099aa94b4886d2b99c827f57ce1a8df6a0e7c3503825d9d0ac10592d644e03"
)

var (
	dappKeystore = &mixin.Keystore{
		ClientID:   "dapp-client-id",
		SessionID:  "dapp-session-id",
		PrivateKey: "dapp-private-key",
	}

	oldEncryption = map[string]string{
		"client_id":   "old-client-id",
		"session_id":  "old-session-id",
		"private_key": "old-private-key",
	}
)

func encryptionConfig(values map[string]string) *viper.Viper {
	v := viper.New()
	for name, value := range values {
		v.Set("encryption."+name, value)
	}
	return v
}

func mustKeys(t *testing.T, v *viper.Viper) [][]byte {
	t.Helper()
	keys, err := ProvideKeys(v, dappKeystore)
	if err != nil {
		t.Fatalf("ProvideKeys failed: %v", err)
	}
	return keys
}

func TestProvideKeys(t *testing.T) {
	both := *dappKeystore
	both.SessionPrivateKey = "dapp-session-private-key"

	sessionOnly := both
	sessionOnly.PrivateKey = ""

	testCases := []struct {
		name       string
		encryption map[string]string
		dapp       *mixin.Keystore
		want       []string
	}{
		{"dapp only", nil, dappKeystore, []string{dappKeyHex}},
		{"dapp session private key", nil, &sessionOnly, []string{dappSessionKeyHex}},
		{"dapp private key takes precedence", nil, &both, []string{dappKeyHex}},
		{"empty encryption", map[string]string{"client_id": "", "session_id": "", "private_key": ""}, dappKeystore, []string{dappKeyHex}},
		{"encryption", oldEncryption, dappKeystore, []string{oldKeyHex, dappKeyHex}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			keys, err := ProvideKeys(encryptionConfig(tc.encryption), tc.dapp)
			if err != nil {
				t.Fatalf("ProvideKeys failed: %v", err)
			}

			var got []string
			for _, key := range keys {
				got = append(got, hex.EncodeToString(key))
			}

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got keys %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProvideKeysIncomplete(t *testing.T) {
	names := []string{"client_id", "session_id", "private_key"}

	// every combination with one or two of the three fields set
	for mask := 1; mask < 7; mask++ {
		values := map[string]string{}
		var missing []string
		for i, name := range names {
			if mask&(1<<i) != 0 {
				values[name] = oldEncryption[name]
			} else {
				missing = append(missing, "encryption."+name)
			}
		}

		want := "incomplete encryption config, missing: " + strings.Join(missing, ", ")
		t.Run(strings.Join(missing, ","), func(t *testing.T) {
			// matching the whole message also proves no config value is leaked
			if _, err := ProvideKeys(encryptionConfig(values), dappKeystore); err == nil || err.Error() != want {
				t.Errorf("got error %v, want %q", err, want)
			}
		})
	}
}

func TestStoreEncryptionKeystore(t *testing.T) {
	ctx := context.Background()
	db := openMemoryDB(t)

	dappOnly := mustKeys(t, encryptionConfig(nil))
	withOld := mustKeys(t, encryptionConfig(oldEncryption))

	oldKey, err := hex.DecodeString(oldKeyHex)
	if err != nil {
		t.Fatal(err)
	}

	newWallet := func(id string) *core.Wallet {
		return &core.Wallet{UserID: id, Label: "label", SessionID: "session", PinToken: "token", PrivateKey: "private", Pin: "pin-" + id, SpendKey: "spend-" + id}
	}

	// old: created while the old keystore was still the dapp keystore
	// dapp: created after the keystore was replaced, before encryption is configured
	// new: created after encryption is configured
	wallets := []*core.Wallet{newWallet("old"), newWallet("dapp"), newWallet("new")}
	for i, keys := range [][][]byte{{oldKey}, dappOnly, withOld} {
		if err := New(db, keys).Create(ctx, wallets[i]); err != nil {
			t.Fatalf("Create failed: %v", err)
		}
	}

	s := New(db, withOld)
	for _, want := range wallets {
		got, err := s.Find(ctx, want.UserID)
		if err != nil {
			t.Fatalf("Find %s failed: %v", want.UserID, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Find %s: got %+v, want %+v", want.UserID, got, want)
		}
	}

	list, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if !reflect.DeepEqual(list, wallets) {
		t.Errorf("List returned unexpected wallets")
	}

	// the new wallet is encrypted by the old keystore's key, not by the dapp key
	if _, err := New(db, [][]byte{oldKey}).Find(ctx, "new"); err != nil {
		t.Errorf("new wallet is not encrypted by the encryption key: %v", err)
	}
	if _, err := New(db, dappOnly).Find(ctx, "new"); err == nil {
		t.Error("new wallet must not be encrypted by the dapp key")
	}
}

func TestStoreDecryptFailed(t *testing.T) {
	const (
		pin      = "secret-pin"
		spendKey = "secret-spend-key"
	)

	keys := mustKeys(t, encryptionConfig(oldEncryption))

	unknown := make([]byte, 32)
	unknown[0] = 1

	testCases := []struct {
		name             string
		pinKey, spendKey []byte
		want             string
	}{
		{"unknown key", unknown, unknown, "failed to decrypt PIN: gcm.Open failed: cipher: message authentication failed"},
		{"different keys", keys[0], keys[1], "failed to decrypt SpendKey: gcm.Open failed: cipher: message authentication failed"},
		{"different keys reversed", keys[1], keys[0], "failed to decrypt PIN: gcm.Open failed: cipher: message authentication failed"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			encryptedPin, err := encrypt(tc.pinKey, pin)
			if err != nil {
				t.Fatal(err)
			}
			encryptedSpendKey, err := encrypt(tc.spendKey, spendKey)
			if err != nil {
				t.Fatal(err)
			}

			db := openMemoryDB(t)
			if _, err := db.Exec("INSERT", "user", "label", "session", "token", encryptedPin, "private", encryptedSpendKey); err != nil {
				t.Fatal(err)
			}

			// matching the whole message also proves no secret is leaked
			w, err := New(db, keys).Find(context.Background(), "user")
			if w != nil || err == nil || err.Error() != tc.want {
				t.Errorf("got error %v, want %q", err, tc.want)
			}
		})
	}
}

// memoryDB is a minimal sql driver that keeps inserted wallets in memory.
// Rows hold the values in the order of columns; a query with an argument
// filters by user_id.
type memoryDB struct {
	rows [][]driver.Value
}

func openMemoryDB(t *testing.T) *nap.DB {
	t.Helper()
	sql.Register(t.Name(), &memoryDB{})
	db, err := nap.Open(t.Name(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func (m *memoryDB) Open(string) (driver.Conn, error)    { return m, nil }
func (m *memoryDB) Prepare(string) (driver.Stmt, error) { return m, nil }
func (m *memoryDB) Begin() (driver.Tx, error)           { return nil, driver.ErrSkip }
func (m *memoryDB) Close() error                        { return nil }
func (m *memoryDB) NumInput() int                       { return -1 }

func (m *memoryDB) Exec(args []driver.Value) (driver.Result, error) {
	m.rows = append(m.rows, append([]driver.Value(nil), args...))
	return driver.RowsAffected(1), nil
}

func (m *memoryDB) Query(args []driver.Value) (driver.Rows, error) {
	var rows [][]driver.Value
	for _, row := range m.rows {
		if len(args) == 0 || row[0] == args[0] {
			rows = append(rows, row)
		}
	}
	return &memoryRows{rows: rows}, nil
}

type memoryRows struct {
	rows [][]driver.Value
}

func (r *memoryRows) Columns() []string { return columns }
func (r *memoryRows) Close() error      { return nil }

func (r *memoryRows) Next(dest []driver.Value) error {
	if len(r.rows) == 0 {
		return io.EOF
	}
	copy(dest, r.rows[0])
	r.rows = r.rows[1:]
	return nil
}
