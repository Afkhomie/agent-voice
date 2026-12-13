package inject

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeBin(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
echo "$@" >> "` + dir + `/calls.log"
`
	os.WriteFile(dir+"/xdotool", []byte(script), 0o755)
	os.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("AGENT_VOICE_INJECT", "xdotool")
	t.Cleanup(func() { os.Setenv("PATH", os.Getenv("PATH")) })
	return dir + "/calls.log"
}

func readCalls(t *testing.T, log string) string {
	t.Helper()
	b, err := os.ReadFile(log)
	if err != nil {
		return ""
	}
	return string(b)
}

func TestTypeText(t *testing.T) {
	log := fakeBin(t)
	ctx := context.Background()
	if err := TypeText(ctx, "hello world"); err != nil {
		t.Fatal(err)
	}
	got := readCalls(t, log)
	want := "type --delay 12 -- hello world\n"
	if got != want {
		t.Fatalf("calls = %q, want %q", got, want)
	}
}

func TestKey(t *testing.T) {
	log := fakeBin(t)
	ctx := context.Background()
	if err := Key(ctx, "Return"); err != nil {
		t.Fatal(err)
	}
	if got := readCalls(t, log); got != "key Return\n" {
		t.Fatalf("calls = %q", got)
	}
}

func TestEraseSpaces(t *testing.T) {
	log := fakeBin(t)
	ctx := context.Background()
	if err := EraseSpaces(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if got := readCalls(t, log); got != "key --repeat 2 --delay 20 BackSpace\n" {
		t.Fatalf("calls = %q", got)
	}
}

func TestNormalizeCapsOn(t *testing.T) {
	log := fakeBin(t)
	ctx := context.Background()
	if err := NormalizeCaps(ctx, true); err != nil {
		t.Fatal(err)
	}
	if got := readCalls(t, log); got != "key Caps_Lock\n" {
		t.Fatalf("calls = %q", got)
	}
}

func TestNormalizeCapsOffDoesNothing(t *testing.T) {
	log := fakeBin(t)
	ctx := context.Background()
	if err := NormalizeCaps(ctx, false); err != nil {
		t.Fatal(err)
	}
	if got := readCalls(t, log); got != "" {
		t.Fatalf("expected no calls, got %q", got)
	}
}

func TestYdotoolKeyAndType(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
echo "$@" >> "` + dir + `/calls.log"
cat > "` + dir + `/stdin.log"
`
	os.WriteFile(dir+"/ydotool", []byte(script), 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("AGENT_VOICE_INJECT", "ydotool")

	ctx := context.Background()
	if err := Key(ctx, "Return"); err != nil {
		t.Fatal(err)
	}
	if err := TypeText(ctx, "hi there"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dir + "/calls.log")
	want := "key 28:1 28:0\ntype -d 12 -f -\n"
	if string(got) != want {
		t.Fatalf("calls = %q, want %q", got, want)
	}
	stdin, _ := os.ReadFile(dir + "/stdin.log")
	if string(stdin) != "hi there" {
		t.Fatalf("stdin = %q", stdin)
	}
}

func TestYdotoolUnsupportedKey(t *testing.T) {
	t.Setenv("AGENT_VOICE_INJECT", "ydotool")
	if err := Key(context.Background(), "ctrl+a"); err == nil {
		t.Fatal("expected error for unmapped key")
	}
}

// fakeBins installs logging fakes for the named tools as the only PATH
// entries and resets all backend/session env to neutral, returning the
// bin dir and a fresh empty XDG_RUNTIME_DIR.
func fakeBins(t *testing.T, names ...string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		// Absolute /bin/cat: PATH in these tests contains only the fakes.
		script := "#!/bin/sh\necho \"$@\" >> \"" + dir + "/" + name + ".log\"\n" +
			"/bin/cat > \"" + dir + "/" + name + ".stdin\" 2>/dev/null || true\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runtimeDir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("AGENT_VOICE_INJECT", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "")
	return dir, runtimeDir
}

func TestWtypeKeyTypeErase(t *testing.T) {
	dir, _ := fakeBins(t, "wtype")
	t.Setenv("AGENT_VOICE_INJECT", "wtype")

	ctx := context.Background()
	if err := TypeText(ctx, "hi there"); err != nil {
		t.Fatal(err)
	}
	// Checked here: later fake invocations overwrite the stdin capture.
	stdin, err := os.ReadFile(filepath.Join(dir, "wtype.stdin"))
	if err != nil {
		t.Fatal(err)
	}
	if string(stdin) != "hi there" {
		t.Fatalf("stdin = %q", stdin)
	}
	if err := Key(ctx, "Return"); err != nil {
		t.Fatal(err)
	}
	if err := Key(ctx, "Enter"); err != nil {
		t.Fatal(err)
	}
	if err := EraseSpaces(ctx, 2); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "wtype.log"))
	if err != nil {
		t.Fatal(err)
	}
	want := "-d 12 -\n-k Return\n-k Return\n-k BackSpace -k BackSpace\n"
	if string(got) != want {
		t.Fatalf("calls = %q, want %q", got, want)
	}
}

func TestBackendAutoPrefersYdotoolWhenReady(t *testing.T) {
	_, runtimeDir := fakeBins(t, "ydotool", "wtype")
	// A ydotoold socket in XDG_RUNTIME_DIR makes ydotool ready.
	if err := os.WriteFile(filepath.Join(runtimeDir, ".ydotool_socket"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	if got := Backend(); got != "ydotool" {
		t.Fatalf("Backend() = %q, want ydotool", got)
	}
}

func TestBackendAutoWaylandUsesWtype(t *testing.T) {
	dir, _ := fakeBins(t, "wtype", "xdotool")
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	// No ydotoold socket: auto must pick wtype over xdotool on Wayland.
	if got := Backend(); got != "wtype" {
		t.Fatalf("Backend() = %q, want wtype", got)
	}
	if err := TypeText(context.Background(), "sent via wtype"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "wtype.log"))
	if string(got) != "-d 12 -\n" {
		t.Fatalf("wtype calls = %q", got)
	}
}

func TestBackendAutoWaylandFallsBackToXdotool(t *testing.T) {
	fakeBins(t, "xdotool")
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	if got := Backend(); got != "xdotool" {
		t.Fatalf("Backend() = %q, want xdotool", got)
	}
}

func TestBackendInvalidOverrideFallsBackToAuto(t *testing.T) {
	fakeBins(t, "wtype")
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("AGENT_VOICE_INJECT", "bogus")
	if got := Backend(); got != "wtype" {
		t.Fatalf("Backend() = %q, want wtype", got)
	}
}

func TestMissingXdotoolOnWaylandHint(t *testing.T) {
	fakeBins(t) // PATH has no injector binaries at all
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("AGENT_VOICE_INJECT", "xdotool")
	err := TypeText(context.Background(), "hello")
	if err == nil {
		t.Fatal("expected error when xdotool is missing")
	}
	if !strings.Contains(err.Error(), "XWayland") {
		t.Fatalf("error = %q, want XWayland hint", err)
	}
}

func TestOnWayland(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	if !OnWayland() {
		t.Fatal("XDG_SESSION_TYPE=wayland should count as Wayland")
	}
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if OnWayland() {
		t.Fatal("x11 session should not count as Wayland")
	}
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	if !OnWayland() {
		t.Fatal("WAYLAND_DISPLAY should count as Wayland")
	}
}
