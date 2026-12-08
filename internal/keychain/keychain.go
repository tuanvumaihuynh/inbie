package keychain

import (
	"errors"
	"fmt"
)

// The outcomes a keychain call reports. ErrRefused covers every way the person or macOS
// keeps the item closed: a denied or cancelled prompt, or a prompt that cannot be shown.
var (
	ErrNotFound              = errors.New("keychain item not found")
	ErrMissingEntitlement    = errors.New("the data protection keychain needs a signed build with a keychain access group")
	ErrRefused               = errors.New("the keychain refused access")
	ErrInteractionNotAllowed = fmt.Errorf("%w: it is locked or needs a prompt that is not allowed", ErrRefused)
	ErrUnsupported           = errors.New("the keychain is only available on macOS")

	errDuplicateItem = errors.New("keychain item already exists")
)

// The OSStatus values that have a sentinel.
const (
	statusSuccess               = 0
	statusAuthFailed            = -25293
	statusDuplicateItem         = -25299
	statusItemNotFound          = -25300
	statusInteractionNotAllowed = -25308
	statusMissingEntitlement    = -34018
	statusUserCanceled          = -128
)

// StatusError is an OSStatus from Security.framework that has no sentinel.
type StatusError struct {
	Status  int32
	Message string
}

func (e *StatusError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("keychain status %d", e.Status)
	}

	return fmt.Sprintf("keychain status %d: %s", e.Status, e.Message)
}

// statusError returns the error for status, or nil for success.
func statusError(status int32) error {
	switch status {
	case statusSuccess:
		return nil
	case statusItemNotFound:
		return ErrNotFound
	case statusDuplicateItem:
		return errDuplicateItem
	case statusMissingEntitlement:
		return ErrMissingEntitlement
	case statusInteractionNotAllowed:
		return ErrInteractionNotAllowed
	case statusAuthFailed, statusUserCanceled:
		return ErrRefused
	default:
		return &StatusError{Status: status}
	}
}

// Option configures a Keychain in New.
type Option func(*cfg)

type cfg struct {
	accessGroup string
}

// AccessGroup keeps the items in the data protection keychain, shared with the apps of
// group. Without it the items go to the login keychain, which needs no signed build.
func AccessGroup(group string) Option {
	return func(c *cfg) {
		c.accessGroup = group
	}
}

func (c *cfg) validate(service string) error {
	if service == "" {
		return errors.New("service is required")
	}

	return nil
}

// Keychain keeps generic passwords of one service, each under an account name.
type Keychain struct {
	service string
	cfg     cfg
	sec     *security
}

// New returns the Keychain of service.
func New(service string, opts ...Option) (*Keychain, error) {
	var c cfg
	for _, opt := range opts {
		opt(&c)
	}

	if err := c.validate(service); err != nil {
		return nil, fmt.Errorf("new keychain: %w", err)
	}

	sec, err := loadSecurity()
	if err != nil {
		return nil, fmt.Errorf("load security framework: %w", err)
	}

	return &Keychain{service: service, cfg: c, sec: sec}, nil
}

// constant names a CoreFoundation or Security constant, such as kSecClassGenericPassword.
type constant string

// attr is one key and value of a keychain query. A value is a string, []byte, bool, or
// constant.
type attr struct {
	key   constant
	value any
}

// itemQuery finds the item of account.
func (k *Keychain) itemQuery(account string) []attr {
	q := []attr{
		{key: "kSecClass", value: constant("kSecClassGenericPassword")},
		{key: "kSecAttrService", value: k.service},
		{key: "kSecAttrAccount", value: account},
	}
	if k.cfg.accessGroup != "" {
		q = append(q,
			attr{key: "kSecUseDataProtectionKeychain", value: true},
			attr{key: "kSecAttrAccessGroup", value: k.cfg.accessGroup},
		)
	}

	return q
}

// addQuery adds the item of account with password. In the data protection keychain the
// item stays readable after the first unlock, so the core can sync while the screen is
// locked.
func (k *Keychain) addQuery(account, password string) []attr {
	q := append(k.itemQuery(account), attr{key: "kSecValueData", value: []byte(password)})
	if k.cfg.accessGroup != "" {
		q = append(q, attr{key: "kSecAttrAccessible", value: constant("kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly")})
	}

	return q
}

// readQuery returns the password of account.
func (k *Keychain) readQuery(account string) []attr {
	return append(k.itemQuery(account),
		attr{key: "kSecReturnData", value: true},
		attr{key: "kSecMatchLimit", value: constant("kSecMatchLimitOne")},
	)
}

// ReadPassword returns the password of account, or ErrNotFound.
func (k *Keychain) ReadPassword(account string) (string, error) {
	data, err := k.sec.copyMatchingData(k.readQuery(account))
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}

	return string(data), nil
}

// WritePassword stores password for account, replacing the one stored before.
//
// A stored item is deleted and added again, not updated. An update keeps the item's access
// list, so after the core is signed differently, such as an ad-hoc build replaced by a
// signed one, the core could write the new password but still not read it.
func (k *Keychain) WritePassword(account, password string) error {
	err := k.sec.add(k.addQuery(account, password))
	if errors.Is(err, errDuplicateItem) {
		err = k.sec.delete(k.itemQuery(account))
		if err == nil || errors.Is(err, ErrNotFound) {
			err = k.sec.add(k.addQuery(account, password))
		}
	}

	if err != nil {
		return fmt.Errorf("write password: %w", err)
	}

	return nil
}

// DeletePassword deletes the password of account, or returns ErrNotFound.
func (k *Keychain) DeletePassword(account string) error {
	if err := k.sec.delete(k.itemQuery(account)); err != nil {
		return fmt.Errorf("delete password: %w", err)
	}

	return nil
}
