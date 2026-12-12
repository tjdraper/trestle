package keychain

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <stdlib.h>
#include <string.h>
#include <Security/Security.h>

static CFMutableDictionaryRef trestle_query(const char *service, const char *account) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFStringRef s = CFStringCreateWithCString(NULL, service, kCFStringEncodingUTF8);
	CFStringRef a = CFStringCreateWithCString(NULL, account, kCFStringEncodingUTF8);
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, s);
	CFDictionarySetValue(q, kSecAttrAccount, a);
	CFRelease(s);
	CFRelease(a);
	return q;
}

typedef struct {
	OSStatus status;
	void *data;
	long length;
} trestle_item;

static trestle_item trestle_read(const char *service, const char *account) {
	trestle_item item = {0, NULL, 0};
	CFMutableDictionaryRef q = trestle_query(service, account);
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef result = NULL;
	item.status = SecItemCopyMatching(q, &result);
	CFRelease(q);
	if (item.status != errSecSuccess) {
		return item;
	}
	CFDataRef d = (CFDataRef)result;
	item.length = CFDataGetLength(d);
	item.data = malloc(item.length > 0 ? item.length : 1);
	memcpy(item.data, CFDataGetBytePtr(d), item.length);
	CFRelease(result);
	return item;
}

static OSStatus trestle_add(const char *service, const char *account, const void *data, long length) {
	CFMutableDictionaryRef q = trestle_query(service, account);
	CFDataRef d = CFDataCreate(NULL, data, length);
	CFDictionarySetValue(q, kSecValueData, d);
	CFDictionarySetValue(q, kSecAttrAccessible, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly);
	OSStatus status = SecItemAdd(q, NULL);
	CFRelease(d);
	CFRelease(q);
	return status;
}

static OSStatus trestle_delete(const char *service, const char *account) {
	CFMutableDictionaryRef q = trestle_query(service, account);
	OSStatus status = SecItemDelete(q);
	CFRelease(q);
	return status;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// The Security framework's status codes, as Go constants for comparing an OSStatus with.
const (
	errSecSuccess      = 0
	errSecItemNotFound = -25300
)

// ErrNotFound is returned for an item the Keychain doesn't have.
var ErrNotFound = errors.New("keychain: no such item")

// Read returns the secret stored for service and account.
func Read(service, account string) ([]byte, error) {
	cs, ca := C.CString(service), C.CString(account)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(ca))
	item := C.trestle_read(cs, ca)
	if item.status == errSecItemNotFound {
		return nil, ErrNotFound
	}
	if item.status != errSecSuccess {
		return nil, fmt.Errorf("keychain: reading an item: OSStatus %d", int(item.status))
	}
	defer C.free(item.data)
	return C.GoBytes(item.data, C.int(item.length)), nil
}

// Add stores a secret for service and account, which mustn't have one yet.
func Add(service, account string, secret []byte) error {
	if len(secret) == 0 {
		return errors.New("keychain: an empty secret")
	}
	cs, ca := C.CString(service), C.CString(account)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(ca))
	cd := C.CBytes(secret)
	defer C.free(cd)
	if status := C.trestle_add(cs, ca, cd, C.long(len(secret))); status != errSecSuccess {
		return fmt.Errorf("keychain: adding an item: OSStatus %d", int(status))
	}
	return nil
}

// Delete removes the secret stored for service and account, if there is one.
func Delete(service, account string) error {
	cs, ca := C.CString(service), C.CString(account)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(ca))
	status := C.trestle_delete(cs, ca)
	if status != errSecSuccess && status != errSecItemNotFound {
		return fmt.Errorf("keychain: deleting an item: OSStatus %d", int(status))
	}
	return nil
}
