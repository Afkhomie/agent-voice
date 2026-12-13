//go:build windows

package inject

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// Windows text-injection backend: SendInput (user32.dll) with
// KEYEVENTF_UNICODE for text, synthesised key events for named keys.
// Works in any terminal that accepts synthetic keyboard input
// (Windows Terminal, conhost, PowerShell, VS Code, ...).
//
// Stdlib-only on purpose (syscall.NewLazyDLL): no x/sys/windows
// dependency, matching the repo's lean go.mod policy.
//
// Caveat: SendInput is refused for processes at a higher integrity
// level than the caller (e.g. an elevated terminal) and into UAC
// secure desktops. Dictation into a non-elevated terminal is the
// supported case; see README.

const inputKeyboard = 1 // INPUT_KEYBOARD

// Types mirror winuser.h. INPUT is a union sized by its largest member
// (MOUSEINPUT: 32 bytes on amd64, 24 on 386), so input.u below uses the
// MOUSEINPUT shape purely for sizing and the keyboard fields are overlaid
// onto it in sendInput. That yields sizeof(INPUT) = 40 (amd64/arm64) or
// 28 (386) from unsafe.Sizeof, with no hardcoded per-arch padding. Passing
// a keyboard-only size (32/24) would make SendInput reject the call.
type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type inputUnion struct {
	// MOUSEINPUT field shape; only the size/alignment matter here.
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type input struct {
	typ uint32
	u   inputUnion
}

// Compile-time guard: sizeof(INPUT) is 40 on 64-bit, 28 on 32-bit
// (16 + 3*sizeof(uintptr)). Fails to compile if input grows past that.
var _ [1 - 2*(unsafe.Sizeof(input{})-(16+3*unsafe.Sizeof(uintptr(0))))]byte

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	procSendInput   = user32.NewProc("SendInput")
	procGetKeyState = user32.NewProc("GetKeyState")
)

// TypeText types text into the focused window via KEYEVENTF_UNICODE
// events. Override/validate with AGENT_VOICE_INJECT=sendinput.
func TypeText(ctx context.Context, text string) error {
	if text == "" {
		return nil
	}
	if err := backendEnvError(runtime.GOOS, os.Getenv("AGENT_VOICE_INJECT")); err != nil {
		return err
	}
	return sendKeyEvents(ctx, keyEventsForText(text))
}

// Key sends key presses. Supported names match vkForKey:
// "Return", "BackSpace", "Caps_Lock", "Tab", "Space", "Escape".
func Key(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	if err := backendEnvError(runtime.GOOS, os.Getenv("AGENT_VOICE_INJECT")); err != nil {
		return err
	}
	var events []keyEvent
	for _, k := range keys {
		ev, err := keyEventsForKey(k)
		if err != nil {
			return err
		}
		events = append(events, ev...)
	}
	return sendKeyEvents(ctx, events)
}

// EraseSpaces sends n BackSpace presses.
func EraseSpaces(ctx context.Context, n int) error {
	if n <= 0 {
		return nil
	}
	if err := backendEnvError(runtime.GOOS, os.Getenv("AGENT_VOICE_INJECT")); err != nil {
		return err
	}
	return sendKeyEvents(ctx, keyEventsForBackspaces(n))
}

// CapsOn reports whether Caps Lock is toggled on, via
// GetKeyState(VK_CAPITAL). The dictation path currently tracks caps
// state in the keys machine instead; this is exported for callers
// (and doctor checks) that need the live state.
func CapsOn() bool {
	r, _, _ := procGetKeyState.Call(uintptr(vkCapsLock))
	return r&1 != 0
}

// sendKeyEvents delivers events in chunks, honouring ctx between
// chunks so a cancelled dictation stops mid-text rather than after it.
func sendKeyEvents(ctx context.Context, events []keyEvent) error {
	for _, chunk := range chunkKeyEvents(events, sendInputChunk) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := sendInput(chunk); err != nil {
			return err
		}
	}
	return nil
}

func sendInput(events []keyEvent) error {
	if len(events) == 0 {
		return nil
	}
	inputs := make([]input, len(events))
	for i, e := range events {
		inputs[i].typ = inputKeyboard
		// Overlay the keyboard member onto the union (see inputUnion).
		*(*keybdInput)(unsafe.Pointer(&inputs[i].u)) = keybdInput{
			wVk:     e.vk,
			wScan:   e.scan,
			dwFlags: e.flags,
		}
	}
	n, _, callErr := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		uintptr(unsafe.Sizeof(input{})),
	)
	if int(n) != len(inputs) {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("SendInput: %w", callErr)
		}
		return fmt.Errorf("SendInput: inserted %d of %d events (GetLastError=%v)", n, len(inputs), syscall.GetLastError())
	}
	return nil
}
