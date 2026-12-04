package keychain

import (
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// keychainTestEnv turns on the tests that write to the real keychain.
const keychainTestEnv = "INBIE_KEYCHAIN_TEST"

func loadTestSecurity(t *testing.T) *security {
	t.Helper()

	sec, err := loadSecurity()
	require.NoError(t, err)

	return sec
}

func TestDictionary(t *testing.T) {
	sec := loadTestSecurity(t)

	dict, err := sec.dictionary([]attr{
		{key: "kSecClass", value: constant("kSecClassGenericPassword")},
		{key: "kSecAttrService", value: "dev.inbie.account ü"},
		{key: "kSecAttrAccount", value: ""},
		{key: "kSecValueData", value: []byte("s3cret")},
		{key: "kSecReturnData", value: true},
		{key: "kSecUseDataProtectionKeychain", value: false},
	})
	require.NoError(t, err)
	defer sec.cfRelease(dict)

	value := func(key constant) cfRef {
		ref, err := sec.constant(key)
		require.NoError(t, err)

		v := sec.cfDictionaryGetValue(dict, ref)
		require.NotZero(t, v, key)

		return v
	}

	class, err := sec.constant("kSecClassGenericPassword")
	require.NoError(t, err)
	assert.Equal(t, class, value("kSecClass"))
	assert.Equal(t, "dev.inbie.account ü", sec.goString(value("kSecAttrService")))
	assert.Empty(t, sec.goString(value("kSecAttrAccount")))
	assert.Equal(t, []byte("s3cret"), sec.goBytes(value("kSecValueData")))
	assert.Equal(t, sec.cfBooleanTrue, value("kSecReturnData"))
	assert.Equal(t, sec.cfBooleanFalse, value("kSecUseDataProtectionKeychain"))
}

func TestDictionaryRejectsUnknownValues(t *testing.T) {
	sec := loadTestSecurity(t)

	_, err := sec.dictionary([]attr{{key: "kSecAttrAccount", value: 7}})
	require.EqualError(t, err, "kSecAttrAccount has a value of type int")

	_, err = sec.dictionary([]attr{{key: "kSecNoSuchKey", value: "x"}})
	require.ErrorContains(t, err, "find kSecNoSuchKey")

	_, err = sec.dictionary(nil)
	require.EqualError(t, err, "empty dictionary")
}

func TestStatusErrorHasSecurityMessage(t *testing.T) {
	sec := loadTestSecurity(t)

	err := sec.statusError(-25291)
	var statusErr *StatusError
	require.ErrorAs(t, err, &statusErr)
	assert.NotEmpty(t, statusErr.Message)

	assert.ErrorIs(t, sec.statusError(-25300), ErrNotFound)
}

// TestLoginKeychain writes to the user's login keychain, so it runs only with
// INBIE_KEYCHAIN_TEST=1. It deletes what it adds.
func TestLoginKeychain(t *testing.T) {
	if os.Getenv(keychainTestEnv) != "1" {
		t.Skipf("set %s=1 to use the real keychain", keychainTestEnv)
	}

	k, err := New(fmt.Sprintf("dev.inbie.test.%d", os.Getpid()))
	require.NoError(t, err)

	const account = "1"
	t.Cleanup(func() {
		if err := k.DeletePassword(account); err != nil {
			assert.ErrorIs(t, err, ErrNotFound)
		}
	})

	_, err = k.ReadPassword(account)
	require.ErrorIs(t, err, ErrNotFound)

	require.NoError(t, k.WritePassword(account, "s3cret-ü"))
	password, err := k.ReadPassword(account)
	require.NoError(t, err)
	assert.Equal(t, "s3cret-ü", password)

	require.NoError(t, k.WritePassword(account, "changed"))
	password, err = k.ReadPassword(account)
	require.NoError(t, err)
	assert.Equal(t, "changed", password)

	require.NoError(t, k.DeletePassword(account))
	_, err = k.ReadPassword(account)
	require.ErrorIs(t, err, ErrNotFound)
	require.ErrorIs(t, k.DeletePassword(account), ErrNotFound)
}

// TestDataProtectionKeychainNeedsSignedBuild checks that an unsigned test binary gets
// ErrMissingEntitlement from the data protection keychain. It runs only with
// INBIE_KEYCHAIN_TEST=1.
func TestDataProtectionKeychainNeedsSignedBuild(t *testing.T) {
	if os.Getenv(keychainTestEnv) != "1" {
		t.Skipf("set %s=1 to use the real keychain", keychainTestEnv)
	}

	k, err := New(fmt.Sprintf("dev.inbie.test.%d", os.Getpid()), AccessGroup("ABCDE12345.dev.inbie.test"))
	require.NoError(t, err)

	const account = "1"
	t.Cleanup(func() {
		_ = k.DeletePassword(account)
	})

	require.ErrorIs(t, k.WritePassword(account, "s3cret"), ErrMissingEntitlement)
}
