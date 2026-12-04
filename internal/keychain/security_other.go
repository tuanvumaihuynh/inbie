//go:build !darwin

package keychain

type security struct{}

func loadSecurity() (*security, error) {
	return nil, ErrUnsupported
}

func (*security) add([]attr) error {
	return ErrUnsupported
}

func (*security) update(_, _ []attr) error {
	return ErrUnsupported
}

func (*security) delete([]attr) error {
	return ErrUnsupported
}

func (*security) copyMatchingData([]attr) ([]byte, error) {
	return nil, ErrUnsupported
}
