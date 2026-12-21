package sessions

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>
#include <stdlib.h>

// trestle_resolve_alias returns the path a Finder alias file leads to, for the caller to free, or
// NULL when it isn't an alias or its target can't be found. It never shows UI or mounts a volume,
// since listing a folder mustn't stop for a server's sign-in.
static char *trestle_resolve_alias(const char *path) {
	@autoreleasepool {
		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		NSData *bookmark = [NSURL bookmarkDataWithContentsOfURL:url error:nil];
		if (bookmark == nil) {
			return NULL;
		}
		NSURL *target = [NSURL URLByResolvingBookmarkData:bookmark
		                                          options:NSURLBookmarkResolutionWithoutUI | NSURLBookmarkResolutionWithoutMounting
		                                    relativeToURL:nil
		                              bookmarkDataIsStale:nil
		                                            error:nil];
		if (target == nil || target.path == nil) {
			return NULL;
		}
		return strdup(target.path.fileSystemRepresentation);
	}
}

// trestle_write_alias makes a Finder alias at path leading to target, and returns 1 when it did.
static int trestle_write_alias(const char *target, const char *path) {
	@autoreleasepool {
		NSURL *targetURL = [NSURL fileURLWithPath:[NSString stringWithUTF8String:target]];
		NSData *bookmark = [targetURL bookmarkDataWithOptions:NSURLBookmarkCreationSuitableForBookmarkFile
		                       includingResourceValuesForKeys:nil
		                                        relativeToURL:nil
		                                                error:nil];
		if (bookmark == nil) {
			return 0;
		}
		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		return [NSURL writeBookmarkData:bookmark toURL:url options:0 error:nil] ? 1 : 0;
	}
}
*/
import "C"

import (
	"bytes"
	"errors"
	"io"
	"os"
	"unsafe"
)

// aliasMagic starts every Finder alias file. Checking it first keeps Foundation from opening
// every ordinary file in a folder being listed.
var aliasMagic = []byte("book\x00\x00\x00\x00mark\x00\x00\x00\x00")

// aliasTarget returns the path the Finder alias at path leads to, and false when path isn't an
// alias or its target can't be found.
func aliasTarget(path string) (string, bool) {
	if !startsLikeAlias(path) {
		return "", false
	}
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	target := C.trestle_resolve_alias(cPath)
	if target == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(target))
	return C.GoString(target), true
}

func startsLikeAlias(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, len(aliasMagic))
	if _, err := io.ReadFull(f, head); err != nil {
		return false
	}
	return bytes.Equal(head, aliasMagic)
}

// writeAlias makes a Finder alias, for tests: Go test files can't use cgo.
func writeAlias(target, path string) error {
	cTarget := C.CString(target)
	defer C.free(unsafe.Pointer(cTarget))
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	if C.trestle_write_alias(cTarget, cPath) != 1 {
		return errors.New("making a Finder alias failed")
	}
	return nil
}
