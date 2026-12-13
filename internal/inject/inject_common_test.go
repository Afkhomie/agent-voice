package inject

import (
	"reflect"
	"testing"
)

// Tests for the platform-neutral conversion logic in inject_common.go.
// These run on Linux CI; the Windows SendInput call itself lives in
// inject_windows.go and is verified by cross-compilation
// (GOOS=windows go vet/build), not by these tests.

func TestVKForKey(t *testing.T) {
	cases := map[string]uint16{
		"Return":    vkReturn,
		"return":    vkReturn,
		"Enter":     vkReturn,
		"BackSpace": vkBackspace,
		"backspace": vkBackspace,
		"Caps_Lock": vkCapsLock,
		"capslock":  vkCapsLock,
		"Tab":       vkTab,
		"Space":     vkSpace,
		"Escape":    vkEscape,
		"esc":       vkEscape,
	}
	for name, want := range cases {
		got, ok := vkForKey(name)
		if !ok || got != want {
			t.Errorf("vkForKey(%q) = (%#x, %v), want (%#x, true)", name, got, ok, want)
		}
	}
	for _, name := range []string{"", "ctrl+a", "F13", "Returnx"} {
		if _, ok := vkForKey(name); ok {
			t.Errorf("vkForKey(%q) unexpectedly ok", name)
		}
	}
}

func TestKeyEventsForKey(t *testing.T) {
	got, err := keyEventsForKey("Return")
	if err != nil {
		t.Fatal(err)
	}
	want := []keyEvent{{vk: vkReturn}, {vk: vkReturn, flags: keyEventKeyUp}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
	if _, err := keyEventsForKey("ctrl+a"); err == nil {
		t.Fatal("expected error for unsupported key")
	}
}

func TestKeyEventsForTextASCII(t *testing.T) {
	got := keyEventsForText("Hi")
	want := []keyEvent{
		{scan: 'H', flags: keyEventUnicode},
		{scan: 'H', flags: keyEventUnicode | keyEventKeyUp},
		{scan: 'i', flags: keyEventUnicode},
		{scan: 'i', flags: keyEventUnicode | keyEventKeyUp},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
	if got := keyEventsForText(""); len(got) != 0 {
		t.Fatalf("empty text: got %d events, want 0", len(got))
	}
}

func TestKeyEventsForTextNonBMP(t *testing.T) {
	// U+1F600 must become a surrogate pair (D83D DE00), two down/up pairs.
	got := keyEventsForText("\U0001F600")
	wantScans := []uint16{0xD83D, 0xD83D, 0xDE00, 0xDE00}
	if len(got) != len(wantScans) {
		t.Fatalf("events = %+v, want %d events", got, len(wantScans))
	}
	for i, e := range got {
		if e.scan != wantScans[i] || e.vk != 0 || e.flags&keyEventUnicode == 0 {
			t.Errorf("event %d = %+v, want scan %#x unicode", i, e, wantScans[i])
		}
	}
	if got[0].flags&keyEventKeyUp != 0 || got[1].flags&keyEventKeyUp == 0 {
		t.Fatalf("down/up flags wrong: %+v", got)
	}
}

func TestKeyEventsForBackspaces(t *testing.T) {
	got := keyEventsForBackspaces(2)
	want := []keyEvent{
		{vk: vkBackspace}, {vk: vkBackspace, flags: keyEventKeyUp},
		{vk: vkBackspace}, {vk: vkBackspace, flags: keyEventKeyUp},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
	if got := keyEventsForBackspaces(0); len(got) != 0 {
		t.Fatalf("n=0: got %d events, want 0", len(got))
	}
}

func TestChunkKeyEvents(t *testing.T) {
	events := keyEventsForText("hello") // 10 events
	chunks := chunkKeyEvents(events, 4)
	if len(chunks) != 3 || len(chunks[0]) != 4 || len(chunks[1]) != 4 || len(chunks[2]) != 2 {
		t.Fatalf("chunks = %v, want sizes 4,4,2", chunks)
	}
	// Default size applies when size <= 0.
	if chunks := chunkKeyEvents(events, 0); len(chunks) != 1 {
		t.Fatalf("default chunk: got %d chunks, want 1", len(chunks))
	}
	if chunks := chunkKeyEvents(nil, 4); len(chunks) != 0 {
		t.Fatalf("empty: got %d chunks, want 0", len(chunks))
	}
}

func TestBackendEnvError(t *testing.T) {
	ok := [][2]string{
		{"windows", ""}, {"windows", "sendinput"},
		{"linux", ""}, {"linux", "xdotool"}, {"linux", "ydotool"},
		{"darwin", "xdotool"},
	}
	for _, c := range ok {
		if err := backendEnvError(c[0], c[1]); err != nil {
			t.Errorf("backendEnvError(%q,%q) = %v, want nil", c[0], c[1], err)
		}
	}
	bad := [][2]string{
		{"windows", "xdotool"}, {"windows", "ydotool"}, {"windows", "bogus"},
		{"linux", "sendinput"}, {"linux", "bogus"},
	}
	for _, c := range bad {
		if err := backendEnvError(c[0], c[1]); err == nil {
			t.Errorf("backendEnvError(%q,%q) = nil, want error", c[0], c[1])
		}
	}
}
