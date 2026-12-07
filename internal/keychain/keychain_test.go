package keychain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatusError(t *testing.T) {
	tests := []struct {
		status int32
		want   error
	}{
		{status: -25300, want: ErrNotFound},
		{status: -25299, want: errDuplicateItem},
		{status: -34018, want: ErrMissingEntitlement},
		{status: -25308, want: ErrInteractionNotAllowed},
		{status: -25308, want: ErrRefused},
		{status: -25293, want: ErrRefused},
		{status: -128, want: ErrRefused},
	}

	for _, tt := range tests {
		assert.ErrorIs(t, statusError(tt.status), tt.want, tt.status)
	}

	require.NoError(t, statusError(0))

	err := statusError(-25291)
	var statusErr *StatusError
	require.ErrorAs(t, err, &statusErr)
	assert.Equal(t, int32(-25291), statusErr.Status)
	assert.EqualError(t, err, "keychain status -25291")

	statusErr.Message = "No keychain is available."
	assert.EqualError(t, err, "keychain status -25291: No keychain is available.")
}

func TestNewRequiresService(t *testing.T) {
	_, err := New("")
	require.EqualError(t, err, "new keychain: service is required")
}

func TestLoginKeychainQueries(t *testing.T) {
	k := &Keychain{service: "dev.inbie.account"}

	item := []attr{
		{key: "kSecClass", value: constant("kSecClassGenericPassword")},
		{key: "kSecAttrService", value: "dev.inbie.account"},
		{key: "kSecAttrAccount", value: "7"},
	}
	assert.Equal(t, item, k.itemQuery("7"))
	assert.Equal(t, append(item, attr{key: "kSecValueData", value: []byte("s3cret")}), k.addQuery("7", "s3cret"))
	assert.Equal(t, append(item,
		attr{key: "kSecReturnData", value: true},
		attr{key: "kSecMatchLimit", value: constant("kSecMatchLimitOne")},
	), k.readQuery("7"))
	assert.Equal(t, []attr{{key: "kSecValueData", value: []byte("new")}}, passwordUpdate("new"))
}

func TestDataProtectionKeychainQueries(t *testing.T) {
	k := &Keychain{service: "dev.inbie.account", cfg: cfg{accessGroup: "TEAM123.dev.inbie"}}

	item := []attr{
		{key: "kSecClass", value: constant("kSecClassGenericPassword")},
		{key: "kSecAttrService", value: "dev.inbie.account"},
		{key: "kSecAttrAccount", value: "7"},
		{key: "kSecUseDataProtectionKeychain", value: true},
		{key: "kSecAttrAccessGroup", value: "TEAM123.dev.inbie"},
	}
	assert.Equal(t, item, k.itemQuery("7"))
	assert.Equal(t, append(item,
		attr{key: "kSecValueData", value: []byte("s3cret")},
		attr{key: "kSecAttrAccessible", value: constant("kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly")},
	), k.addQuery("7", "s3cret"))
}

func TestAccessGroupOption(t *testing.T) {
	var c cfg
	AccessGroup("TEAM123.dev.inbie")(&c)
	assert.Equal(t, "TEAM123.dev.inbie", c.accessGroup)
}
