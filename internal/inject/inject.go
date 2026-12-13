package inject

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Text injection backends and auto-detection order:
//
//	ydotool  uinput, works on X11 and Wayland, needs ydotoold running
//	wtype    Wayland virtual-keyboard protocol, only on compositors that
//	         implement it (wlroots-based, KWin); not GNOME/Mutter
//	xdotool  XTEST, X11 only (on Wayland it reaches XWayland windows only)
//
// Override with AGENT_VOICE_INJECT=ydotool|wtype|xdotool; any other value
// (including empty) means auto-detect. See docs/wayland.md for the
// compositor matrix behind this ordering.

const (
	backendXdotool = "xdotool"
	backendYdotool = "ydotool"
	backendWtype   = "wtype"
)

// OnWayland reports whether this process runs in a Wayland session.
func OnWayland() bool {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return true
	}
	return strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland")
}

// Backend resolves the injection backend that will be used: the
// AGENT_VOICE_INJECT override when set to a known backend, otherwise
// ydotool when ready, then wtype on Wayland, then xdotool.
func Backend() string {
	switch override := strings.ToLower(os.Getenv("AGENT_VOICE_INJECT")); override {
	case backendYdotool, backendWtype, backendXdotool:
		return override
	}
	if ydotoolReady() {
		return backendYdotool
	}
	if OnWayland() && wtypeReady() {
		return backendWtype
	}
	return backendXdotool
}

func wtypeReady() bool {
	_, err := exec.LookPath(backendWtype)
	return err == nil
}

// YdotoolSocket returns the ydotoold socket path in use, or "".
// The socket lives in XDG_RUNTIME_DIR (user-run ydotoold) or /tmp
// (distro system unit, usually root-owned - still tried).
func YdotoolSocket() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		p := filepath.Join(dir, ".ydotool_socket")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if _, err := os.Stat("/tmp/.ydotool_socket"); err == nil {
		return "/tmp/.ydotool_socket"
	}
	return ""
}

// requireBinary returns a descriptive error when the resolved backend is
// not installed, instead of a bare exec lookup failure.
func requireBinary(name string) error {
	if _, err := exec.LookPath(name); err == nil {
		return nil
	}
	return fmt.Errorf("inject: %s not found: %s", name, installHint(name))
}

func installHint(name string) string {
	switch name {
	case backendYdotool:
		return "install ydotool and run ydotoold (see docs/wayland.md)"
	case backendWtype:
		return "install wtype (needs a Wayland compositor with virtual-keyboard support; GNOME/Mutter does not have it, use ydotool there)"
	case backendXdotool:
		if OnWayland() {
			return "xdotool only reaches X11/XWayland windows; on Wayland install ydotool (+ydotoold) or wtype (see docs/wayland.md)"
		}
		return "install xdotool, or ydotool (+ydotoold) (see docs/wayland.md)"
	}
	return ""
}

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
	switch Backend() {
	case backendYdotool:
		if err := requireBinary(backendYdotool); err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, "ydotool", "type", "-d", "12", "-f", "-")
		cmd.Stdin = strings.NewReader(text)
		return runCmd(cmd, "ydotool type")
	case backendWtype:
		if err := requireBinary(backendWtype); err != nil {
			return err
		}
		// Stdin form avoids argv length limits and texts starting with "-".
		cmd := exec.CommandContext(ctx, "wtype", "-d", "12", "-")
		cmd.Stdin = strings.NewReader(text)
		return runCmd(cmd, "wtype type")
	default:
		if err := requireBinary(backendXdotool); err != nil {
			return err
		}
		return run(ctx, "xdotool", "type", "--delay", "12", "--", text)
	}
}

// Key sends a key press. Supported names: "Return", "BackSpace", "Caps_Lock"
// ("Enter" is an alias for "Return"). On the xdotool and wtype backends key
// names are passed through to the tool; ydotool is limited to the mapped
// keys above because it takes raw evdev keycodes.
func Key(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	switch Backend() {
	case backendYdotool:
		if err := requireBinary(backendYdotool); err != nil {
			return err
		}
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
	case backendWtype:
		if err := requireBinary(backendWtype); err != nil {
			return err
		}
		args := make([]string, 0, len(keys)*2)
		for _, k := range keys {
			args = append(args, "-k", wtypeKeyName(k))
		}
		return run(ctx, "wtype", args...)
	default:
		if err := requireBinary(backendXdotool); err != nil {
			return err
		}
		args := append([]string{"key"}, keys...)
		return run(ctx, "xdotool", args...)
	}
}

// wtypeKeyName maps xdotool-style names to XKB keysym names wtype accepts.
// Return, BackSpace and Caps_Lock are already valid XKB names.
func wtypeKeyName(name string) string {
	if strings.EqualFold(name, "enter") {
		return "Return"
	}
	return name
}

// EraseSpaces sends n BackSpace presses.
func EraseSpaces(ctx context.Context, n int) error {
	if n <= 0 {
		return nil
	}
	switch Backend() {
	case backendYdotool:
		if err := requireBinary(backendYdotool); err != nil {
			return err
		}
		args := []string{"key"}
		for i := 0; i < n; i++ {
			args = append(args, fmt.Sprintf("%d:1", keyBackspace), fmt.Sprintf("%d:0", keyBackspace))
		}
		return run(ctx, "ydotool", args...)
	case backendWtype:
		if err := requireBinary(backendWtype); err != nil {
			return err
		}
		args := make([]string, 0, n*2)
		for i := 0; i < n; i++ {
			args = append(args, "-k", "BackSpace")
		}
		return run(ctx, "wtype", args...)
	default:
		if err := requireBinary(backendXdotool); err != nil {
			return err
		}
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

// ydotoolReady reports whether the ydotool client and its daemon socket
// are both usable.
func ydotoolReady() bool {
	if _, err := exec.LookPath(backendYdotool); err != nil {
		return false
	}
	return YdotoolSocket() != ""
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
