//go:build darwin

package secrets

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Security.framework is loaded at run time through purego so the gateway keeps
// building with CGO_ENABLED=0. Calling SecItem* from this process, instead of
// running /usr/bin/security, makes the item's default ACL trust this
// program's code signature: the gateway reads it silently, any other program
// triggers the system authorization prompt.
//
// The item lives in the file-based login keychain (no
// kSecUseDataProtectionKeychain): the data protection keychain needs a
// keychain-access-groups entitlement and provisioning profile.

const (
	errSecItemNotFound    = -25300
	errSecDuplicateItem   = -25299
	kCFStringEncodingUTF8 = 0x08000100
)

type securityAPI struct {
	cfRelease               func(uintptr)
	cfDictionaryCreate      func(allocator uintptr, keys, values unsafe.Pointer, count int64, keyCallBacks, valueCallBacks uintptr) uintptr
	cfStringCreateWithBytes func(allocator uintptr, bytes unsafe.Pointer, count int64, encoding uint32, external bool) uintptr
	cfDataCreate            func(allocator uintptr, bytes unsafe.Pointer, count int64) uintptr
	cfDataGetLength         func(data uintptr) int64
	cfDataGetBytePtr        func(data uintptr) uintptr
	secItemCopyMatching     func(query uintptr, result *uintptr) int32
	secItemAdd              func(attributes uintptr, result uintptr) int32
	secItemUpdate           func(query, attributes uintptr) int32
	secItemDelete           func(query uintptr) int32

	class, classGenericPassword, attrService, attrAccount, valueData, returnData, matchLimit, matchLimitOne, booleanTrue uintptr
	keyCallBacks, valueCallBacks                                                                                         uintptr
}

var loadSecurityAPI = sync.OnceValues(func() (*securityAPI, error) {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	sec, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	a := &securityAPI{}
	purego.RegisterLibFunc(&a.cfRelease, cf, "CFRelease")
	purego.RegisterLibFunc(&a.cfDictionaryCreate, cf, "CFDictionaryCreate")
	purego.RegisterLibFunc(&a.cfStringCreateWithBytes, cf, "CFStringCreateWithBytes")
	purego.RegisterLibFunc(&a.cfDataCreate, cf, "CFDataCreate")
	purego.RegisterLibFunc(&a.cfDataGetLength, cf, "CFDataGetLength")
	purego.RegisterLibFunc(&a.cfDataGetBytePtr, cf, "CFDataGetBytePtr")
	purego.RegisterLibFunc(&a.secItemCopyMatching, sec, "SecItemCopyMatching")
	purego.RegisterLibFunc(&a.secItemAdd, sec, "SecItemAdd")
	purego.RegisterLibFunc(&a.secItemUpdate, sec, "SecItemUpdate")
	purego.RegisterLibFunc(&a.secItemDelete, sec, "SecItemDelete")
	// Exported constants are global CFTypeRef variables: read their value.
	for _, c := range []struct {
		handle uintptr
		name   string
		dst    *uintptr
	}{
		{sec, "kSecClass", &a.class},
		{sec, "kSecClassGenericPassword", &a.classGenericPassword},
		{sec, "kSecAttrService", &a.attrService},
		{sec, "kSecAttrAccount", &a.attrAccount},
		{sec, "kSecValueData", &a.valueData},
		{sec, "kSecReturnData", &a.returnData},
		{sec, "kSecMatchLimit", &a.matchLimit},
		{sec, "kSecMatchLimitOne", &a.matchLimitOne},
		{cf, "kCFBooleanTrue", &a.booleanTrue},
	} {
		addr, err := purego.Dlsym(c.handle, c.name)
		if err != nil {
			return nil, err
		}
		*c.dst = **(**uintptr)(unsafe.Pointer(&addr)) //nolint:gosec // G103: addr is the dlsym address of an exported CFTypeRef global; read its value
	}
	// The callback structs themselves are passed by address.
	if a.keyCallBacks, err = purego.Dlsym(cf, "kCFTypeDictionaryKeyCallBacks"); err != nil {
		return nil, err
	}
	if a.valueCallBacks, err = purego.Dlsym(cf, "kCFTypeDictionaryValueCallBacks"); err != nil {
		return nil, err
	}
	return a, nil
})

type securityItem struct {
	service string
	account string
}

func newSecurityItem(service, account string) keychainItem {
	return &securityItem{service: service, account: account}
}

// cfScope releases every CoreFoundation object it created.
type cfScope struct {
	api  *securityAPI
	refs []uintptr
}

func (s *cfScope) own(ref uintptr) uintptr {
	if ref != 0 {
		s.refs = append(s.refs, ref)
	}
	return ref
}

func (s *cfScope) release() {
	for _, ref := range s.refs {
		s.api.cfRelease(ref)
	}
}

func (s *cfScope) string(v string) uintptr {
	b := []byte(v)
	return s.own(s.api.cfStringCreateWithBytes(0, unsafe.Pointer(unsafe.SliceData(b)), int64(len(b)), kCFStringEncodingUTF8, false)) //nolint:gosec // G103: CoreFoundation copies len(b) bytes during the call
}

func (s *cfScope) data(v []byte) uintptr {
	if len(v) == 0 {
		v = []byte{}
	}
	return s.own(s.api.cfDataCreate(0, unsafe.Pointer(unsafe.SliceData(v)), int64(len(v)))) //nolint:gosec // G103: CoreFoundation copies len(v) bytes during the call
}

func (s *cfScope) dict(pairs ...uintptr) uintptr {
	n := len(pairs) / 2
	keys, values := make([]uintptr, n), make([]uintptr, n)
	for i := range n {
		keys[i], values[i] = pairs[2*i], pairs[2*i+1]
	}
	return s.own(s.api.cfDictionaryCreate(0, unsafe.Pointer(unsafe.SliceData(keys)), unsafe.Pointer(unsafe.SliceData(values)), int64(n), s.api.keyCallBacks, s.api.valueCallBacks)) //nolint:gosec // G103: arrays of CF references, retained and copied by CFDictionaryCreate
}

func (k *securityItem) scope() (*cfScope, error) {
	api, err := loadSecurityAPI()
	if err != nil {
		return nil, &Error{Message: "无法加载系统钥匙串框架"}
	}
	return &cfScope{api: api}, nil
}

func (k *securityItem) query(s *cfScope, extra ...uintptr) uintptr {
	a := s.api
	return s.dict(append([]uintptr{a.class, a.classGenericPassword, a.attrService, s.string(k.service), a.attrAccount, s.string(k.account)}, extra...)...)
}

// statusError never includes item data; the OSStatus identifies the cause.
func statusError(action string, status int32) error {
	return &Error{Message: fmt.Sprintf("%s失败（OSStatus %d），请解锁登录钥匙串并允许 MCP Gateway 访问", action, status)}
}

func (k *securityItem) Load() ([]byte, bool, error) {
	s, err := k.scope()
	if err != nil {
		return nil, false, err
	}
	defer s.release()
	a := s.api
	var result uintptr
	status := a.secItemCopyMatching(k.query(s, a.returnData, a.booleanTrue, a.matchLimit, a.matchLimitOne), &result)
	if status == errSecItemNotFound {
		return nil, false, nil
	}
	if status != 0 {
		return nil, false, statusError("读取系统钥匙串凭据", status)
	}
	s.own(result)
	n := a.cfDataGetLength(result)
	ptr := a.cfDataGetBytePtr(result)
	if n == 0 || ptr == 0 {
		return []byte{}, true, nil
	}
	return append([]byte(nil), unsafe.Slice(*(**byte)(unsafe.Pointer(&ptr)), n)...), true, nil //nolint:gosec // G103: copy n bytes out of the CFData before it is released
}

// Save creates the item with the default ACL that trusts only this program,
// or replaces the data of the existing item in place, which keeps its ACL.
// Each call is one atomic SecItem operation: the item never disappears or
// holds a partial payload.
func (k *securityItem) Save(data []byte) error {
	s, err := k.scope()
	if err != nil {
		return err
	}
	defer s.release()
	a := s.api
	value := s.data(data)
	status := a.secItemAdd(k.query(s, a.valueData, value), 0)
	if status == errSecDuplicateItem {
		status = a.secItemUpdate(k.query(s), s.dict(a.valueData, value))
	}
	if status != 0 {
		return statusError("保存系统钥匙串凭据", status)
	}
	return nil
}

func (k *securityItem) Delete() error {
	s, err := k.scope()
	if err != nil {
		return err
	}
	defer s.release()
	if status := s.api.secItemDelete(k.query(s)); status != 0 && status != errSecItemNotFound {
		return statusError("删除系统钥匙串凭据", status)
	}
	return nil
}
