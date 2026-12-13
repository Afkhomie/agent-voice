package inject

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf16"
)

// Platform-neutral conversion logic shared by the Linux (inject.go) and
// Windows (inject_windows.go) backends. Everything here is pure value
// mapping (key names -> virtual-key codes, text -> UTF-16 code units) so
// it can be unit-tested on any OS; only the final SendInput call in
// inject_windows.go is Windows-specific.

// Virtual-key codes (winuser.h) and KEYBDINPUT flags used by the Windows
// backend. Defined here, untyped, so the mapping is testable on Linux.
const (
	vkBackspace = 0x08 // VK_BACK
	vkTab       = 0x09 // VK_TAB
	vkReturn    = 0x0D // VK_RETURN
	vkEscape    = 0x1B // VK_ESCAPE
	vkSpace     = 0x20 // VK_SPACE
	vkCapsLock  = 0x14 // VK_CAPITAL

	keyEventUnicode = 0x0001 // KEYEVENTF_UNICODE
	keyEventKeyUp   = 0x0002 // KEYEVENTF_KEYUP

	// sendInputChunk bounds one SendInput call on Windows. A single call
	// queues its events atomically, so chunking keeps partial-text
	// failures (and ctx cancellation) observable instead of all-or-nothing.
	sendInputChunk = 128 // events (2 per key press / UTF-16 unit)
)

// keyEvent is one half of a key press (down or up) in backend-neutral
// form. On Windows it becomes a KEYBDINPUT: vk set for named keys, scan
// set to the UTF-16 code unit with keyEventUnicode for text.
type keyEvent struct {
	vk    uint16
	scan  uint16
	flags uint32
}

// vkForKey maps the key names used by callers (xdotool names) to Windows
// virtual-key codes. Mirrors the ydotool subset, plus Tab/Space/Escape
// which terminals commonly need.
func vkForKey(name string) (uint16, bool) {
	switch strings.ToLower(name) {
	case "return", "enter":
		return vkReturn, true
	case "backspace":
		return vkBackspace, true
	case "caps_lock", "capslock":
		return vkCapsLock, true
	case "tab":
		return vkTab, true
	case "space":
		return vkSpace, true
	case "escape", "esc":
		return vkEscape, true
	}
	return 0, false
}

// keyEventsForKey returns the down+up pair for one named key.
func keyEventsForKey(name string) ([]keyEvent, error) {
	vk, ok := vkForKey(name)
	if !ok {
		return nil, fmt.Errorf("sendinput: unsupported key %q", name)
	}
	return []keyEvent{{vk: vk}, {vk: vk, flags: keyEventKeyUp}}, nil
}

// keyEventsForText returns down+up unicode events for text, one pair per
// UTF-16 code unit. utf16.Encode splits runes outside the BMP (emoji
// etc.) into surrogate pairs, which SendInput expects.
func keyEventsForText(text string) []keyEvent {
	units := utf16.Encode([]rune(text))
	events := make([]keyEvent, 0, len(units)*2)
	for _, u := range units {
		events = append(events,
			keyEvent{scan: u, flags: keyEventUnicode},
			keyEvent{scan: u, flags: keyEventUnicode | keyEventKeyUp},
		)
	}
	return events
}

// keyEventsForBackspaces returns n BackSpace down+up pairs.
func keyEventsForBackspaces(n int) []keyEvent {
	events := make([]keyEvent, 0, 2*n)
	for i := 0; i < n; i++ {
		events = append(events,
			keyEvent{vk: vkBackspace},
			keyEvent{vk: vkBackspace, flags: keyEventKeyUp},
		)
	}
	return events
}

// chunkKeyEvents splits events into runs of at most size events.
func chunkKeyEvents(events []keyEvent, size int) [][]keyEvent {
	if size <= 0 {
		size = sendInputChunk
	}
	var chunks [][]keyEvent
	for len(events) > 0 {
		n := size
		if n > len(events) {
			n = len(events)
		}
		chunks = append(chunks, events[:n])
		events = events[n:]
	}
	return chunks
}

// backendEnvError reports an AGENT_VOICE_INJECT value that names a backend
// unavailable on this OS. Pure (takes the value) so it is testable anywhere.
func backendEnvError(goos, val string) error {
	if val == "" {
		return nil
	}
	if goos == "windows" {
		if val == "sendinput" {
			return nil
		}
		return fmt.Errorf("AGENT_VOICE_INJECT=%s not available on windows (use sendinput)", val)
	}
	switch val {
	case "xdotool", "ydotool":
		return nil
	}
	return fmt.Errorf("AGENT_VOICE_INJECT=%s: unknown backend (xdotool|ydotool on linux, sendinput on windows)", val)
}

// NormalizeCaps toggles Caps_Lock off when caps is currently on,
// so injected text isn't uppercase. Shared: each backend maps
// "Caps_Lock" onto its own mechanism.
func NormalizeCaps(ctx context.Context, capsOn bool) error {
	if !capsOn {
		return nil
	}
	return Key(ctx, "Caps_Lock")
}
