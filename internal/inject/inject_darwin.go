//go:build darwin && cgo

package inject

/*
#cgo CFLAGS: -mmacosx-version-min=10.9
#cgo LDFLAGS: -framework CoreGraphics -framework ApplicationServices -framework CoreFoundation

#include <CoreGraphics/CoreGraphics.h>
#include <ApplicationServices/ApplicationServices.h>
#include <stdint.h>

// Returns 0 when the process is trusted to post synthetic events
// (Accessibility permission), 1 when it is not.
static int av_cg_trusted(void) {
	return AXIsProcessTrustedWithOptions(NULL) ? 0 : 1;
}

// Posts one chunk of UTF-16 code units as a key down/up pair with the
// unicode string attached. Returns 0 on success, 2 if event creation
// failed.
static int av_cg_post_unicode(const uint16_t *chars, int len) {
	if (len <= 0) {
		return 0;
	}
	for (int down = 1; down >= 0; down--) {
		CGEventRef e = CGEventCreateKeyboardEvent(NULL, 0, down != 0);
		if (e == NULL) {
			return 2;
		}
		CGEventKeyboardSetUnicodeString(e, (size_t)len, chars);
		CGEventSetFlags(e, 0);
		CGEventPost(kCGSessionEventTap, e);
		CFRelease(e);
	}
	return 0;
}

// Posts a key down/up pair for a virtual keycode. Returns 0 on success,
// 2 if event creation failed.
static int av_cg_post_key(uint16_t code) {
	for (int down = 1; down >= 0; down--) {
		CGEventRef e = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)code, down != 0);
		if (e == NULL) {
			return 2;
		}
		CGEventPost(kCGSessionEventTap, e);
		CFRelease(e);
	}
	return 0;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

func cgEventAvailable() error {
	if C.av_cg_trusted() != 0 {
		return errors.New("cgevent: process is not trusted for Accessibility; " +
			"grant it in System Settings > Privacy & Security > Accessibility " +
			"(usually for the terminal running agent-voice), then restart agent-voice")
	}
	return nil
}

func cgTypeChunk(chunk []uint16) error {
	if len(chunk) == 0 {
		return nil
	}
	rc := C.av_cg_post_unicode((*C.uint16_t)(unsafe.Pointer(&chunk[0])), C.int(len(chunk)))
	if rc != 0 {
		return fmt.Errorf("cgevent: CGEventCreateKeyboardEvent failed (rc=%d)", int(rc))
	}
	return nil
}

func cgPressKey(code uint16) error {
	rc := C.av_cg_post_key(C.uint16_t(code))
	if rc != 0 {
		return fmt.Errorf("cgevent: CGEventCreateKeyboardEvent failed (rc=%d)", int(rc))
	}
	return nil
}
