package inject

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Text injection backends: on macOS, CGEvent (CoreGraphics, see macos.go and
// inject_darwin.go) is the default. On Linux, ydotool (uinput — works on X11
// and Wayland) is preferred when its daemon socket exists; xdotool (XTEST,
// X11 only) is the fallback. Override with
// AGENT_VOICE_INJECT=cgevent|ydotool|xdotool.

// evdev keycodes used by the ydotool backend.
const (
	keyBackspace = 14
	keyEnter     = 28
	keyCapsLock  = 58
)

// TypeText types text into the focused window.
func TypeText(ctx context.Context, text string) error {
	if text == "" {
		return nil
	}
	switch selectBackend() {
	case backendCGEvent:
		return typeTextCGEvent(ctx, text)
	case backendYdotool:
		cmd := exec.CommandContext(ctx, "ydotool", "type", "-d", "12", "-f", "-")
		cmd.Stdin = strings.NewReader(text)
		return runCmd(cmd, "ydotool type")
	default:
		return run(ctx, "xdotool", "type", "--delay", "12", "--", text)
	}
}

// Key sends a key press. Supported names: "Return", "BackSpace", "Caps_Lock".
// On the xdotool backend any xdotool key name works; ydotool and cgevent are
// limited to their mapped keys (see ydotoolCode and macKeyCode).
func Key(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	switch selectBackend() {
	case backendCGEvent:
		return keyCGEvent(ctx, keys...)
	case backendYdotool:
		args := make([]string, 0, len(keys)*2+1)
		args = append(args, "key")
		for _, k := range keys {
			code, ok := ydotoolCode(k)
			if !ok {
				return fmt.Errorf("ydotool: unsupported key %q", k)
			}
			args = append(args, fmt.Sprintf("%d:1", code), fmt.Sprintf("%d:0", code))
		}
		return run(ctx, "ydotool", args...)
	}
	args := append([]string{"key"}, keys...)
	return run(ctx, "xdotool", args...)
}

// EraseSpaces sends n BackSpace presses.
func EraseSpaces(ctx context.Context, n int) error {
	if n <= 0 {
		return nil
	}
	switch selectBackend() {
	case backendCGEvent:
		return eraseSpacesCGEvent(ctx, n)
	case backendYdotool:
		args := []string{"key"}
		for i := 0; i < n; i++ {
			args = append(args, fmt.Sprintf("%d:1", keyBackspace), fmt.Sprintf("%d:0", keyBackspace))
		}
		return run(ctx, "ydotool", args...)
	default:
		return run(ctx, "xdotool", "key", "--repeat", strconv.Itoa(n), "--delay", "20", "BackSpace")
	}
}

// NormalizeCaps toggles Caps_Lock off when caps is currently on,
// so injected text isn't uppercase.
func NormalizeCaps(ctx context.Context, capsOn bool) error {
	if !capsOn {
		return nil
	}
	return Key(ctx, "Caps_Lock")
}

func ydotoolCode(name string) (int, bool) {
	switch strings.ToLower(name) {
	case "return", "enter":
		return keyEnter, true
	case "backspace":
		return keyBackspace, true
	case "caps_lock", "capslock":
		return keyCapsLock, true
	}
	return 0, false
}

type backend int

const (
	backendXdotool backend = iota
	backendYdotool
	backendCGEvent
)

// CGEventAvailable reports whether the macOS CGEvent backend can post
// events: on darwin that means the process is trusted for Accessibility;
// elsewhere it explains why not. Used by `agent-voice doctor`.
func CGEventAvailable() error {
	return cgEventAvailable()
}

func selectBackend() backend {
	switch strings.ToLower(os.Getenv("AGENT_VOICE_INJECT")) {
	case "ydotool":
		return backendYdotool
	case "xdotool":
		return backendXdotool
	case "cgevent", "macos", "cg", "ax":
		return backendCGEvent
	}
	if runtime.GOOS == "darwin" {
		return backendCGEvent
	}
	if ydotoolReady() {
		return backendYdotool
	}
	return backendXdotool
}

// ydotoolReady reports whether the ydotool client and its daemon socket
// are both usable. The socket lives in XDG_RUNTIME_DIR (user-run ydotoold)
// or /tmp (distro system unit, usually root-only — still try it).
func ydotoolReady() bool {
	if _, err := exec.LookPath("ydotool"); err != nil {
		return false
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = "/tmp"
	} else {
		// user socket first, then the /tmp fallback the system unit uses
		if _, err := os.Stat(filepath.Join(dir, ".ydotool_socket")); err == nil {
			return true
		}
	}
	_, err := os.Stat(filepath.Join(dir, ".ydotool_socket"))
	if err == nil {
		return true
	}
	_, err = os.Stat("/tmp/.ydotool_socket")
	return err == nil
}

func run(ctx context.Context, name string, args ...string) error {
	return runCmd(exec.CommandContext(ctx, name, args...), name+" "+strings.Join(args, " "))
}

func runCmd(cmd *exec.Cmd, label string) error {
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w (%s)", label, err, out)
	}
	return nil
}
