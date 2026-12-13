package inject

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf16"
)

// macOS CGEvent backend, shared logic. The platform-specific posting
// (cgEventAvailable, cgTypeChunk, cgPressKey) lives in inject_darwin.go
// (darwin+cgo) and inject_other.go (everywhere else, returns an error).
//
// Posting events to the session event tap requires the process (usually
// the terminal hosting agent-voice) to be trusted for Accessibility in
// System Settings > Privacy & Security > Accessibility; without it macOS
// silently drops synthetic events, so cgEventAvailable checks first.

// Virtual keycodes (Carbon HIToolbox Events.h), layout independent keys.
const (
	macKeyReturn        = 0x24 // kVK_Return
	macKeyTab           = 0x30 // kVK_Tab
	macKeySpace         = 0x31 // kVK_Space
	macKeyDelete        = 0x33 // kVK_Delete (Backspace on Mac keyboards)
	macKeyEscape        = 0x35 // kVK_Escape
	macKeyCapsLock      = 0x39 // kVK_CapsLock
	macKeyForwardDelete = 0x75 // kVK_ForwardDelete
)

// macKeyCode maps an xdotool-style key name to a macOS virtual keycode.
func macKeyCode(name string) (uint16, bool) {
	switch strings.ToLower(name) {
	case "return", "enter":
		return macKeyReturn, true
	case "backspace":
		return macKeyDelete, true
	case "delete":
		return macKeyForwardDelete, true
	case "caps_lock", "capslock":
		return macKeyCapsLock, true
	case "tab":
		return macKeyTab, true
	case "space":
		return macKeySpace, true
	case "escape", "esc":
		return macKeyEscape, true
	}
	return 0, false
}

// macChunkUnits is how many UTF-16 code units one CGEvent carries.
// Posting a whole transcript as a single unicode string works in most
// apps, but chunking keeps individual events small and lets us pace
// between them so fast targets do not drop characters.
const macChunkUnits = 20

// macTextChunks encodes text as UTF-16 code units split into chunks of at
// most maxUnits units. A chunk never ends between the two halves of a
// surrogate pair.
func macTextChunks(text string, maxUnits int) [][]uint16 {
	if maxUnits <= 0 {
		maxUnits = macChunkUnits
	}
	units := utf16.Encode([]rune(text))
	var chunks [][]uint16
	for i := 0; i < len(units); {
		end := i + maxUnits
		if end > len(units) {
			end = len(units)
		}
		// Do not split a surrogate pair across chunks.
		if end < len(units) && units[end-1] >= 0xD800 && units[end-1] <= 0xDBFF && end-1 > i {
			end--
		}
		chunk := make([]uint16, end-i)
		copy(chunk, units[i:end])
		chunks = append(chunks, chunk)
		i = end
	}
	return chunks
}

func typeTextCGEvent(ctx context.Context, text string) error {
	if err := cgEventAvailable(); err != nil {
		return err
	}
	chunks := macTextChunks(text, macChunkUnits)
	for i, chunk := range chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := cgTypeChunk(chunk); err != nil {
			return err
		}
		if i+1 < len(chunks) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Millisecond):
			}
		}
	}
	return nil
}

func keyCGEvent(ctx context.Context, keys ...string) error {
	if err := cgEventAvailable(); err != nil {
		return err
	}
	codes := make([]uint16, 0, len(keys))
	for _, k := range keys {
		code, ok := macKeyCode(k)
		if !ok {
			return fmt.Errorf("cgevent: unsupported key %q", k)
		}
		codes = append(codes, code)
	}
	return pressKeysCGEvent(ctx, codes...)
}

func eraseSpacesCGEvent(ctx context.Context, n int) error {
	if err := cgEventAvailable(); err != nil {
		return err
	}
	codes := make([]uint16, 0, n)
	for i := 0; i < n; i++ {
		codes = append(codes, macKeyDelete)
	}
	return pressKeysCGEvent(ctx, codes...)
}

func pressKeysCGEvent(ctx context.Context, codes ...uint16) error {
	for _, code := range codes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := cgPressKey(code); err != nil {
			return err
		}
	}
	return nil
}
