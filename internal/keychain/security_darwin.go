package keychain

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	coreFoundationPath = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	securityPath       = "/System/Library/Frameworks/Security.framework/Security"

	cfStringEncodingUTF8 = 0x08000100
)

// cfRef is a CoreFoundation object. A ref made by a Create or Copy function is released
// with CFRelease.
type cfRef = uintptr

// security holds the CoreFoundation and Security functions the keychain calls.
type security struct {
	coreFoundation uintptr
	framework      uintptr

	cfRelease                       func(ref cfRef)
	cfStringCreateWithBytes         func(alloc cfRef, bytes *byte, n int, encoding uint32, external bool) cfRef
	cfStringGetLength               func(s cfRef) int
	cfStringGetMaximumSizeForEncode func(length int, encoding uint32) int
	cfStringGetCString              func(s cfRef, buf *byte, size int, encoding uint32) bool
	cfDataCreate                    func(alloc cfRef, bytes *byte, n int) cfRef
	cfDataGetLength                 func(d cfRef) int
	cfDataGetBytePtr                func(d cfRef) *byte
	cfDictionaryCreate              func(alloc cfRef, keys, values *cfRef, n int, keyCallbacks, valueCallbacks uintptr) cfRef
	cfDictionaryGetValue            func(d, key cfRef) cfRef

	secItemAdd                func(attrs cfRef, result *cfRef) int32
	secItemCopyMatching       func(query cfRef, result *cfRef) int32
	secItemUpdate             func(query, attrs cfRef) int32
	secItemDelete             func(query cfRef) int32
	secCopyErrorMessageString func(status int32, reserved uintptr) cfRef

	dictionaryKeyCallbacks   uintptr
	dictionaryValueCallbacks uintptr
	cfBooleanTrue            cfRef
	cfBooleanFalse           cfRef

	mu        sync.Mutex
	constants map[constant]cfRef
}

var loadSecurity = sync.OnceValues(func() (*security, error) {
	coreFoundation, err := purego.Dlopen(coreFoundationPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("open CoreFoundation: %w", err)
	}

	framework, err := purego.Dlopen(securityPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("open Security: %w", err)
	}

	s := &security{
		coreFoundation: coreFoundation,
		framework:      framework,
		constants:      make(map[constant]cfRef),
	}

	funcs := []struct {
		lib  uintptr
		name string
		fn   any
	}{
		{coreFoundation, "CFRelease", &s.cfRelease},
		{coreFoundation, "CFStringCreateWithBytes", &s.cfStringCreateWithBytes},
		{coreFoundation, "CFStringGetLength", &s.cfStringGetLength},
		{coreFoundation, "CFStringGetMaximumSizeForEncoding", &s.cfStringGetMaximumSizeForEncode},
		{coreFoundation, "CFStringGetCString", &s.cfStringGetCString},
		{coreFoundation, "CFDataCreate", &s.cfDataCreate},
		{coreFoundation, "CFDataGetLength", &s.cfDataGetLength},
		{coreFoundation, "CFDataGetBytePtr", &s.cfDataGetBytePtr},
		{coreFoundation, "CFDictionaryCreate", &s.cfDictionaryCreate},
		{coreFoundation, "CFDictionaryGetValue", &s.cfDictionaryGetValue},
		{framework, "SecItemAdd", &s.secItemAdd},
		{framework, "SecItemCopyMatching", &s.secItemCopyMatching},
		{framework, "SecItemUpdate", &s.secItemUpdate},
		{framework, "SecItemDelete", &s.secItemDelete},
		{framework, "SecCopyErrorMessageString", &s.secCopyErrorMessageString},
	}
	for _, f := range funcs {
		if _, err := purego.Dlsym(f.lib, f.name); err != nil {
			return nil, fmt.Errorf("find %s: %w", f.name, err)
		}

		purego.RegisterLibFunc(f.fn, f.lib, f.name)
	}

	if s.dictionaryKeyCallbacks, err = purego.Dlsym(coreFoundation, "kCFTypeDictionaryKeyCallBacks"); err != nil {
		return nil, fmt.Errorf("find kCFTypeDictionaryKeyCallBacks: %w", err)
	}

	if s.dictionaryValueCallbacks, err = purego.Dlsym(coreFoundation, "kCFTypeDictionaryValueCallBacks"); err != nil {
		return nil, fmt.Errorf("find kCFTypeDictionaryValueCallBacks: %w", err)
	}

	if s.cfBooleanTrue, err = readGlobal(coreFoundation, "kCFBooleanTrue"); err != nil {
		return nil, err
	}

	if s.cfBooleanFalse, err = readGlobal(coreFoundation, "kCFBooleanFalse"); err != nil {
		return nil, err
	}

	return s, nil
})

// readGlobal reads an exported global that holds a CoreFoundation object, such as
// kSecClass.
func readGlobal(lib uintptr, name string) (cfRef, error) {
	addr, err := purego.Dlsym(lib, name)
	if err != nil {
		return 0, fmt.Errorf("find %s: %w", name, err)
	}

	// addr points into the framework's data, which Go's collector never moves or frees.
	return **(**cfRef)(unsafe.Pointer(&addr)), nil
}

// constant returns the object that the Security constant name holds.
func (s *security) constant(name constant) (cfRef, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ref, ok := s.constants[name]; ok {
		return ref, nil
	}

	ref, err := readGlobal(s.framework, string(name))
	if err != nil {
		return 0, err
	}

	s.constants[name] = ref

	return ref, nil
}

func (s *security) newString(v string) cfRef {
	b := []byte(v)
	if len(b) == 0 {
		return s.cfStringCreateWithBytes(0, nil, 0, cfStringEncodingUTF8, false)
	}

	return s.cfStringCreateWithBytes(0, &b[0], len(b), cfStringEncodingUTF8, false)
}

func (s *security) newData(v []byte) cfRef {
	if len(v) == 0 {
		return s.cfDataCreate(0, nil, 0)
	}

	return s.cfDataCreate(0, &v[0], len(v))
}

func (s *security) goString(ref cfRef) string {
	if ref == 0 {
		return ""
	}

	size := s.cfStringGetMaximumSizeForEncode(s.cfStringGetLength(ref), cfStringEncodingUTF8) + 1
	buf := make([]byte, size)
	if !s.cfStringGetCString(ref, &buf[0], size, cfStringEncodingUTF8) {
		return ""
	}

	for i, c := range buf {
		if c == 0 {
			return string(buf[:i])
		}
	}

	return string(buf)
}

func (s *security) goBytes(ref cfRef) []byte {
	n := s.cfDataGetLength(ref)
	if n == 0 {
		return []byte{}
	}

	return append([]byte(nil), unsafe.Slice(s.cfDataGetBytePtr(ref), n)...)
}

// dictionary turns attrs into a CFDictionary that the caller releases.
func (s *security) dictionary(attrs []attr) (cfRef, error) {
	keys := make([]cfRef, 0, len(attrs))
	values := make([]cfRef, 0, len(attrs))

	var created []cfRef
	defer func() {
		for _, ref := range created {
			s.cfRelease(ref)
		}
	}()

	for _, a := range attrs {
		key, err := s.constant(a.key)
		if err != nil {
			return 0, err
		}

		var value cfRef
		switch v := a.value.(type) {
		case string:
			value = s.newString(v)
			created = append(created, value)
		case []byte:
			value = s.newData(v)
			created = append(created, value)
		case bool:
			value = s.cfBooleanFalse
			if v {
				value = s.cfBooleanTrue
			}
		case constant:
			if value, err = s.constant(v); err != nil {
				return 0, err
			}
		default:
			return 0, fmt.Errorf("%s has a value of type %T", a.key, a.value)
		}

		keys = append(keys, key)
		values = append(values, value)
	}

	if len(keys) == 0 {
		return 0, errors.New("empty dictionary")
	}

	dict := s.cfDictionaryCreate(0, &keys[0], &values[0], len(keys), s.dictionaryKeyCallbacks, s.dictionaryValueCallbacks)
	if dict == 0 {
		return 0, errors.New("create dictionary")
	}

	return dict, nil
}

func (s *security) withDictionary(attrs []attr, f func(dict cfRef) int32) error {
	dict, err := s.dictionary(attrs)
	if err != nil {
		return fmt.Errorf("build query: %w", err)
	}
	defer s.cfRelease(dict)

	return s.statusError(f(dict))
}

func (s *security) add(attrs []attr) error {
	return s.withDictionary(attrs, func(dict cfRef) int32 {
		return s.secItemAdd(dict, nil)
	})
}

func (s *security) update(query, update []attr) error {
	updateDict, err := s.dictionary(update)
	if err != nil {
		return fmt.Errorf("build update: %w", err)
	}
	defer s.cfRelease(updateDict)

	return s.withDictionary(query, func(dict cfRef) int32 {
		return s.secItemUpdate(dict, updateDict)
	})
}

func (s *security) delete(query []attr) error {
	return s.withDictionary(query, func(dict cfRef) int32 {
		return s.secItemDelete(dict)
	})
}

func (s *security) copyMatchingData(query []attr) ([]byte, error) {
	var data []byte
	err := s.withDictionary(query, func(dict cfRef) int32 {
		var result cfRef
		status := s.secItemCopyMatching(dict, &result)
		if status == statusSuccess && result != 0 {
			data = s.goBytes(result)
			s.cfRelease(result)
		}

		return status
	})

	return data, err
}

// statusError returns the error for status, with Security's own text when it has no
// sentinel.
func (s *security) statusError(status int32) error {
	err := statusError(status)

	var statusErr *StatusError
	if errors.As(err, &statusErr) {
		message := s.secCopyErrorMessageString(status, 0)
		if message != 0 {
			statusErr.Message = s.goString(message)
			s.cfRelease(message)
		}
	}

	return err
}
