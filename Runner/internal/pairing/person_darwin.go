package pairing

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework LocalAuthentication
#import <Foundation/Foundation.h>
#import <LocalAuthentication/LocalAuthentication.h>

// trestle_ask_person returns 1 once the person confirms, 0 when they don't, and -1 when they
// haven't answered within the time limit.
static int trestle_ask_person(const char *reason, int seconds) {
	@autoreleasepool {
		LAContext *context = [[LAContext alloc] init];
		dispatch_semaphore_t answered = dispatch_semaphore_create(0);
		__block int result = 0;
		[context evaluatePolicy:LAPolicyDeviceOwnerAuthentication
		        localizedReason:[NSString stringWithUTF8String:reason]
		                  reply:^(BOOL success, NSError *error) {
			result = success ? 1 : 0;
			dispatch_semaphore_signal(answered);
		}];
		if (dispatch_semaphore_wait(answered, dispatch_time(DISPATCH_TIME_NOW, (int64_t)seconds * NSEC_PER_SEC)) != 0) {
			[context invalidate];
			return -1;
		}
		return result;
	}
}
*/
import "C"

import (
	"context"
	"errors"
	"unsafe"
)

// CheckPassword refuses on the Mac, where the runner asks the person itself through
// LocalAuthentication (Protocol/spec.md §5).
func CheckPassword(_ context.Context, _ string) error {
	return errors.New("pairing: on the Mac, the runner asks the person itself")
}

// askTimeout is how long the person has to answer, in seconds (spec §5).
const askTimeout = 60

// AskPerson asks the person at this Mac for Touch ID or the account password through
// LocalAuthentication, and returns nil once they give it.
func AskPerson(ctx context.Context, reason string) error {
	answered := make(chan C.int, 1)
	go func() {
		cr := C.CString(reason)
		defer C.free(unsafe.Pointer(cr))
		answered <- C.trestle_ask_person(cr, askTimeout)
	}()
	select {
	case result := <-answered:
		if result != 1 {
			return ErrNobodyConfirmed
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
