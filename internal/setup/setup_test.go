package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeEnv installs logging fakes for the named tools as the only PATH
// entries and resets session/injector env to neutral. Returns the bin
// dir and a fresh empty XDG_RUNTIME_DIR.
func fakeEnv(t *testing.T, tools ...string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	for _, tool := range tools {
		if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runtimeDir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("AGENT_VOICE_INJECT", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "")
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	return dir, runtimeDir
}

func wayland(t *testing.T) {
	t.Helper()
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
}

func TestInjectorCheckWaylandXdotoolOnlyFails(t *testing.T) {
	fakeEnv(t, "xdotool")
	wayland(t)
	c := injectorCheck()
	if c.OK || c.Warning {
		t.Fatalf("check = %+v, want required failure", c)
	}
	if !strings.Contains(c.Detail, "XWayland") {
		t.Fatalf("detail = %q, want XWayland warning", c.Detail)
	}
}

func TestInjectorCheckWaylandForcedXdotoolWarns(t *testing.T) {
	fakeEnv(t, "xdotool")
	wayland(t)
	t.Setenv("AGENT_VOICE_INJECT", "xdotool")
	c := injectorCheck()
	if c.OK || !c.Warning {
		t.Fatalf("check = %+v, want warning (deliberate override)", c)
	}
}

func TestInjectorCheckWaylandWtypeOK(t *testing.T) {
	fakeEnv(t, "wtype")
	wayland(t)
	c := injectorCheck()
	if !c.OK {
		t.Fatalf("check = %+v, want OK", c)
	}
	if !strings.Contains(c.Detail, "virtual-keyboard") {
		t.Fatalf("detail = %q, want virtual-keyboard note", c.Detail)
	}
}

func TestInjectorCheckWaylandWtypeOnGNOMEFails(t *testing.T) {
	fakeEnv(t, "wtype")
	wayland(t)
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	c := injectorCheck()
	if c.OK {
		t.Fatalf("check = %+v, want failure on GNOME/Mutter", c)
	}
	if !strings.Contains(c.Detail, "Mutter") {
		t.Fatalf("detail = %q, want Mutter note", c.Detail)
	}
}

func TestInjectorCheckWaylandYdotoolReady(t *testing.T) {
	_, runtimeDir := fakeEnv(t, "ydotool", "wtype")
	if err := os.WriteFile(filepath.Join(runtimeDir, ".ydotool_socket"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wayland(t)
	c := injectorCheck()
	if !c.OK {
		t.Fatalf("check = %+v, want OK", c)
	}
	if !strings.Contains(c.Detail, ".ydotool_socket") {
		t.Fatalf("detail = %q, want socket path", c.Detail)
	}
}

func TestInjectorCheckWaylandYdotoolInstalledNoDaemon(t *testing.T) {
	fakeEnv(t, "ydotool")
	wayland(t)
	t.Setenv("AGENT_VOICE_INJECT", "ydotool")
	c := injectorCheck()
	if c.OK {
		t.Fatalf("check = %+v, want failure when ydotoold is not running", c)
	}
	if !strings.Contains(c.Detail, "ydotoold not running") {
		t.Fatalf("detail = %q, want ydotoold note", c.Detail)
	}
}

func TestInjectorCheckWaylandYdotoolDownXdotoolFallbackFix(t *testing.T) {
	fakeEnv(t, "ydotool", "xdotool")
	wayland(t)
	c := injectorCheck()
	if c.OK {
		t.Fatalf("check = %+v, want failure (xdotool-only on Wayland)", c)
	}
	if !strings.Contains(c.Fix, "ydotoold is not running") {
		t.Fatalf("fix = %q, want ydotoold fix since ydotool is installed", c.Fix)
	}
}

func TestInjectorCheckX11XdotoolOK(t *testing.T) {
	fakeEnv(t, "xdotool")
	t.Setenv("DISPLAY", ":0")
	c := injectorCheck()
	if !c.OK {
		t.Fatalf("check = %+v, want OK on X11", c)
	}
	if !strings.Contains(c.Detail, "[x11]") {
		t.Fatalf("detail = %q, want [x11] suffix", c.Detail)
	}
}

func TestInjectorCheckNoToolsFails(t *testing.T) {
	fakeEnv(t)
	wayland(t)
	c := injectorCheck()
	if c.OK {
		t.Fatalf("check = %+v, want failure with no injector", c)
	}
	if !strings.Contains(c.Detail, "no injector found") {
		t.Fatalf("detail = %q", c.Detail)
	}
}

func TestUinputCheck(t *testing.T) {
	_, runtimeDir := fakeEnv(t, "ydotool")
	orig := uinputAccessible
	t.Cleanup(func() { uinputAccessible = orig })

	uinputAccessible = func() bool { return false }
	c, include := uinputCheck()
	if !include || c.OK || !c.Warning {
		t.Fatalf("check = %+v include=%v, want included warning", c, include)
	}
	if !strings.Contains(c.Fix, "uinput") {
		t.Fatalf("fix = %q, want uinput fix", c.Fix)
	}

	uinputAccessible = func() bool { return true }
	c, include = uinputCheck()
	if !include || !c.OK {
		t.Fatalf("check = %+v include=%v, want included OK", c, include)
	}

	// With a live socket the check is skipped: the daemon proved access.
	if err := os.WriteFile(filepath.Join(runtimeDir, ".ydotool_socket"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, include := uinputCheck(); include {
		t.Fatal("uinput check should be skipped when a ydotoold socket exists")
	}
}
