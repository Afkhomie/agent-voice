package inject

import (
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestMacKeyCode(t *testing.T) {
	cases := map[string]uint16{
		"Return":    macKeyReturn,
		"return":    macKeyReturn,
		"Enter":     macKeyReturn,
		"BackSpace": macKeyDelete,
		"Delete":    macKeyForwardDelete,
		"Caps_Lock": macKeyCapsLock,
		"capslock":  macKeyCapsLock,
		"Tab":       macKeyTab,
		"Space":     macKeySpace,
		"Escape":    macKeyEscape,
		"Esc":       macKeyEscape,
	}
	for name, want := range cases {
		got, ok := macKeyCode(name)
		if !ok || got != want {
			t.Errorf("macKeyCode(%q) = %d, %v; want %d, true", name, got, ok, want)
		}
	}
	if _, ok := macKeyCode("ctrl+a"); ok {
		t.Fatal(`macKeyCode("ctrl+a") unexpectedly mapped`)
	}
	// Lock the numeric values to Carbon HIToolbox Events.h.
	if macKeyReturn != 36 || macKeyDelete != 51 || macKeyCapsLock != 57 ||
		macKeyForwardDelete != 117 || macKeyTab != 48 || macKeySpace != 49 || macKeyEscape != 53 {
		t.Fatalf("keycodes drifted: return=%d delete=%d caps=%d fwd=%d tab=%d space=%d esc=%d",
			macKeyReturn, macKeyDelete, macKeyCapsLock, macKeyForwardDelete, macKeyTab, macKeySpace, macKeyEscape)
	}
}

func flatten(chunks [][]uint16) []uint16 {
	var out []uint16
	for _, c := range chunks {
		out = append(out, c...)
	}
	return out
}

func TestMacTextChunks(t *testing.T) {
	if got := macTextChunks("", 20); len(got) != 0 {
		t.Fatalf("empty text: %d chunks", len(got))
	}

	short := macTextChunks("hi", 20)
	if len(short) != 1 || string(utf16.Decode(short[0])) != "hi" {
		t.Fatalf("short text: %v", short)
	}

	long := macTextChunks(strings.Repeat("x", 45), 20)
	if len(long) != 3 || len(long[0]) != 20 || len(long[1]) != 20 || len(long[2]) != 5 {
		t.Fatalf("long text chunk lengths: %v", []int{len(long[0]), len(long[1]), len(long[2])})
	}

	// 19 ASCII units then an emoji (surrogate pair) at the 20-unit
	// boundary: the pair must not be split across chunks.
	text := strings.Repeat("a", 19) + "\U0001F600bc"
	chunks := macTextChunks(text, 20)
	if len(chunks) != 2 || len(chunks[0]) != 19 || len(chunks[1]) != 4 {
		t.Fatalf("surrogate boundary chunk lengths: got %d chunks", len(chunks))
	}
	if chunks[1][0] != 0xD83D || chunks[1][1] != 0xDE00 {
		t.Fatalf("emoji pair moved incorrectly: % x", chunks[1][:2])
	}
	if !reflect.DeepEqual(flatten(chunks), utf16.Encode([]rune(text))) {
		t.Fatal("reassembled chunks do not match utf16 encoding of input")
	}

	// Non-BMP and accented text round-trips through chunking.
	mixed := "café \U0001F600 日本語テストです"
	if !reflect.DeepEqual(flatten(macTextChunks(mixed, 7)), utf16.Encode([]rune(mixed))) {
		t.Fatal("mixed text does not round-trip")
	}
	for _, c := range macTextChunks(mixed, 7) {
		if len(c) > 7 {
			t.Fatalf("chunk too long: %d", len(c))
		}
		last := c[len(c)-1]
		if last >= 0xD800 && last <= 0xDBFF {
			t.Fatalf("chunk ends with lone high surrogate: % x", c)
		}
	}
}

func TestSelectBackendExplicit(t *testing.T) {
	cases := []struct {
		env  string
		want backend
	}{
		{"cgevent", backendCGEvent},
		{"macos", backendCGEvent},
		{"CGEvent", backendCGEvent},
		{"ydotool", backendYdotool},
		{"xdotool", backendXdotool},
	}
	for _, tc := range cases {
		t.Setenv("AGENT_VOICE_INJECT", tc.env)
		if got := selectBackend(); got != tc.want {
			t.Errorf("AGENT_VOICE_INJECT=%q: got %d, want %d", tc.env, got, tc.want)
		}
	}

	t.Setenv("AGENT_VOICE_INJECT", "")
	got := selectBackend()
	if runtime.GOOS == "darwin" {
		if got != backendCGEvent {
			t.Errorf("darwin default: got %d, want cgevent", got)
		}
	} else if got == backendCGEvent {
		t.Errorf("non-darwin default must not select cgevent, got %d", got)
	}
}
