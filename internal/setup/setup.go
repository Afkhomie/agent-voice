// Package setup implements `agent-voice setup` and `agent-voice doctor`:
// idempotent, non-interactive install + verification so an AI agent (or a
// human) can stand the daemon up from a fresh clone without prompts.
package setup

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Afkhomie/agent-voice/internal/inject"
)

const (
	ConfigDir  = ".config/agent-voice"
	ConfigName = "config.toml"
	ModelURL   = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-tiny.en-q8_0.bin"
)

// Check is one doctor result.
type Check struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail,omitempty"`
	Fix     string `json:"fix,omitempty"`
	Warning bool   `json:"warning,omitempty"`
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ConfigDir, ConfigName)
}

func which(bin string) string {
	p, err := exec.LookPath(bin)
	if err != nil {
		return ""
	}
	return p
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// Checks runs every doctor check. Never fails hard; missing optional pieces
// are warnings, missing required ones are failures.
func Checks(ctx context.Context) []Check {
	var out []Check
	home, _ := os.UserHomeDir()

	// config
	cp := configPath()
	if fileExists(cp) {
		out = append(out, Check{Name: "config", OK: true, Detail: cp})
	} else {
		out = append(out, Check{Name: "config", OK: false, Detail: "missing",
			Fix: "run: agent-voice setup"})
	}

	// whisper STT: server binary + model, or a remote backend
	serverBin := filepath.Join(home, "tools/whisper.cpp/build/bin/whisper-server")
	model := filepath.Join(home, "tools/models/ggml-tiny.en-q8_0.bin")
	if p := which("whisper-server"); p != "" {
		serverBin = p
	}
	if fileExists(serverBin) {
		out = append(out, Check{Name: "whisper-server", OK: true, Detail: serverBin})
	} else {
		out = append(out, Check{Name: "whisper-server", OK: false, Detail: "not found",
			Fix: "build whisper.cpp (cmake -B build && cmake --build build) or set stt.backend=\"remote\" with base_url/model/api_key in config.toml"})
	}
	if fileExists(model) {
		out = append(out, Check{Name: "whisper-model", OK: true, Detail: model})
	} else {
		out = append(out, Check{Name: "whisper-model", OK: false, Detail: "missing",
			Fix: "run: agent-voice setup  (downloads ggml-tiny.en-q8_0.bin)"})
	}

	// injector: resolved by the same backend selection the daemon uses
	// (internal/inject.Backend), so doctor never promises a backend the
	// daemon will not actually drive. See docs/wayland.md.
	out = append(out, injectorCheck())
	if c, include := uinputCheck(); include {
		out = append(out, c)
	}

	// audio capture
	captured := false
	for _, b := range []string{"pw-record", "parec", "arecord"} {
		if p := which(b); p != "" {
			out = append(out, Check{Name: "audio-capture", OK: true, Detail: p})
			captured = true
			break
		}
	}
	if !captured {
		out = append(out, Check{Name: "audio-capture", OK: false, Detail: "no pw-record/parec/arecord",
			Fix: "install pipewire-audio-client-utils or sox"})
	}

	// default audio source exists
	if which("pactl") != "" || which("wpctl") != "" {
		out = append(out, Check{Name: "audio-source", OK: true, Detail: "pactl/wpctl present"})
	} else {
		out = append(out, Check{Name: "audio-source", OK: false, Detail: "no pactl/wpctl",
			Fix: "install pipewire-pulse or pulseaudio-utils"})
	}

	// evdev key capture: needs read access to /dev/input/event*
	if accessibleInput() {
		out = append(out, Check{Name: "evdev", OK: true, Detail: "input devices readable"})
	} else {
		out = append(out, Check{Name: "evdev", OK: false, Detail: "cannot read /dev/input/event*",
			Fix: "add your user to the 'input' group (sudo usermod -aG input $USER) and re-login"})
	}

	// whisper server reachable (optional: only matters when daemon runs)
	if reachable(ctx, "http://127.0.0.1:8080") {
		out = append(out, Check{Name: "whisper-server-up", OK: true, Detail: "127.0.0.1:8080"})
	} else {
		out = append(out, Check{Name: "whisper-server-up", OK: false, Warning: true,
			Detail: "not running (fine until daemon start; systemd unit starts it)",
			Fix:    "whisper-server -m <model> --port 8080"})
	}

	// TTS is optional for dictation-only use
	piper := which("piper")
	if piper == "" {
		piper = filepath.Join(home, "tools/piper/piper")
	}
	if fileExists(piper) {
		out = append(out, Check{Name: "piper-tts", OK: true, Detail: piper})
	} else {
		out = append(out, Check{Name: "piper-tts", OK: false, Warning: true,
			Detail: "not installed (voice mode TTS disabled; dictation still works)",
			Fix:    "install piper for spoken replies"})
	}

	return out
}

// PrintDoctor writes human-readable results; jsonOut switches to JSON.
func PrintDoctor(w io.Writer, jsonOut bool) int {
	checks := Checks(context.Background())
	if jsonOut {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(checks)
	} else {
		fail := 0
		for _, c := range checks {
			mark := "ok"
			if !c.OK {
				if c.Warning {
					mark = "warn"
				} else {
					mark = "FAIL"
					fail++
				}
			}
			fmt.Fprintf(w, "%-6s %-18s %s\n", mark, c.Name, c.Detail)
			if c.Fix != "" && !c.OK {
				fmt.Fprintf(w, "       fix: %s\n", c.Fix)
			}
		}
		fmt.Fprintf(w, "\n%d required check(s) failing\n", fail)
	}
	for _, c := range checks {
		if !c.OK && !c.Warning {
			return 1
		}
	}
	return 0
}

func accessibleInput() bool {
	matches, _ := filepath.Glob("/dev/input/event*")
	for _, m := range matches {
		f, err := os.Open(m)
		if err == nil {
			f.Close()
			return true
		}
	}
	return false
}

func reachable(ctx context.Context, url string) bool {
	c := &http.Client{Timeout: 800 * time.Millisecond}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false
	}
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return true
}

// RunSetup performs the safe, non-interactive parts of installation:
// config file, whisper model download, systemd user unit (with service=true).
// It never prompts; anything requiring privileges is reported, not attempted.
func RunSetup(w io.Writer, withService bool) error {
	home, _ := os.UserHomeDir()

	// 1. config
	cp := configPath()
	if fileExists(cp) {
		fmt.Fprintf(w, "config: exists (%s)\n", cp)
	} else {
		if err := os.MkdirAll(filepath.Dir(cp), 0o755); err != nil {
			return err
		}
		def := DefaultConfigTOML()
		if err := os.WriteFile(cp, []byte(def), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(w, "config: wrote %s\n", cp)
	}

	// 2. whisper model
	model := filepath.Join(home, "tools/models/ggml-tiny.en-q8_0.bin")
	if fileExists(model) {
		fmt.Fprintf(w, "model: exists (%s)\n", model)
	} else {
		fmt.Fprintf(w, "model: downloading %s ...\n", ModelURL)
		if err := os.MkdirAll(filepath.Dir(model), 0o755); err != nil {
			return err
		}
		if err := download(model, ModelURL); err != nil {
			return fmt.Errorf("model download: %w", err)
		}
		fmt.Fprintf(w, "model: wrote %s\n", model)
	}

	// 3. ydotoold user unit on Wayland (needed for text injection there)
	ensureYdotoold(w, home)

	// 4. systemd user unit
	if withService {
		if err := installService(w, home); err != nil {
			fmt.Fprintf(w, "service: %v\n", err)
		}
	}

	// 5. report
	fmt.Fprintln(w, "\nnext: agent-voice doctor   (verify)")
	fmt.Fprintln(w, "      agent-voice           (run in foreground)")
	fmt.Fprintln(w, "      agent-voice --service was requested: systemctl --user start agent-voice")
	return nil
}

func download(dst, url string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func ydotoolSocket() string {
	return inject.YdotoolSocket()
}

// uinputAccessible reports whether this user can open /dev/uinput, which a
// user-run ydotoold needs. A var so tests can stub it. When a ydotoold
// socket already exists the daemon has proven access itself (it may run
// as root via the distro system unit), so doctor skips this check then.
var uinputAccessible = func() bool {
	f, err := os.OpenFile("/dev/uinput", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

func sessionSuffix() string {
	if inject.OnWayland() {
		return " [wayland]"
	}
	if os.Getenv("DISPLAY") != "" {
		return " [x11]"
	}
	return ""
}

func isGNOME() bool {
	return strings.Contains(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")), "gnome")
}

// injectorCheck grades the backend internal/inject.Backend() will resolve
// to, in the current session. Doctor must not report OK for a tool the
// daemon cannot drive here: xdotool on native Wayland reaches XWayland
// windows only, and wtype needs the virtual-keyboard protocol that
// GNOME/Mutter does not implement.
func injectorCheck() Check {
	backend := inject.Backend()
	forced := backend == strings.ToLower(os.Getenv("AGENT_VOICE_INJECT")) && os.Getenv("AGENT_VOICE_INJECT") != ""
	switch backend {
	case "ydotool":
		if which("ydotool") == "" {
			return Check{Name: "injector", OK: false, Detail: "ydotool not found" + sessionSuffix(),
				Fix: "install ydotool (+ydotoold); see docs/wayland.md"}
		}
		if sock := ydotoolSocket(); sock != "" {
			return Check{Name: "injector", OK: true, Detail: "ydotool (" + sock + ")" + sessionSuffix()}
		}
		return Check{Name: "injector", OK: false, Detail: "ydotool installed but ydotoold not running" + sessionSuffix(),
			Fix: "run: agent-voice setup  (installs a user ydotoold unit on Wayland), or start your distro ydotoold unit"}
	case "wtype":
		if which("wtype") == "" {
			return Check{Name: "injector", OK: false, Detail: "wtype not found" + sessionSuffix(),
				Fix: "install wtype, or install ydotool (+ydotoold); see docs/wayland.md"}
		}
		if isGNOME() {
			return Check{Name: "injector", OK: false, Detail: "wtype (" + which("wtype") + ") will not work on GNOME/Mutter: no virtual-keyboard protocol" + sessionSuffix(),
				Fix: "install ydotool (+ydotoold) and run agent-voice setup; see docs/wayland.md"}
		}
		return Check{Name: "injector", OK: true, Detail: "wtype (" + which("wtype") + ") (Wayland virtual-keyboard; wlroots/KWin only)" + sessionSuffix()}
	default: // xdotool
		ydotoolDown := which("ydotool") != "" && ydotoolSocket() == ""
		if which("xdotool") == "" {
			fix := "install ydotool (+ydotoold) or wtype for Wayland, or xdotool for X11; see docs/wayland.md"
			if ydotoolDown {
				fix = "ydotool is installed but ydotoold is not running: run agent-voice setup (starts a user ydotoold unit on Wayland); see docs/wayland.md"
			}
			return Check{Name: "injector", OK: false, Detail: "no injector found (no ydotool/wtype/xdotool)" + sessionSuffix(),
				Fix: fix}
		}
		if inject.OnWayland() {
			fix := "install ydotool (+ydotoold) or wtype and run agent-voice setup; see docs/wayland.md"
			if ydotoolDown {
				fix = "ydotool is installed but ydotoold is not running: run agent-voice setup (starts a user ydotoold unit on Wayland); see docs/wayland.md"
			}
			c := Check{Name: "injector", OK: false,
				Detail: "xdotool (" + which("xdotool") + ") only reaches X11/XWayland windows, not native Wayland apps [wayland]",
				Fix:    fix}
			if forced {
				// Deliberate AGENT_VOICE_INJECT=xdotool on Wayland: warn, do not fail.
				c.Warning = true
				c.Detail += " (forced via AGENT_VOICE_INJECT=xdotool)"
			}
			return c
		}
		return Check{Name: "injector", OK: true, Detail: "xdotool (" + which("xdotool") + ") (X11)" + sessionSuffix()}
	}
}

// uinputCheck diagnoses the common ydotoold failure: daemon installed but
// unable to open /dev/uinput. Only included when ydotool is present, no
// socket exists yet, and injection would fall back to a lesser backend.
func uinputCheck() (Check, bool) {
	if which("ydotool") == "" || ydotoolSocket() != "" {
		return Check{}, false
	}
	if uinputAccessible() {
		return Check{Name: "uinput", OK: true, Detail: "/dev/uinput accessible"}, true
	}
	return Check{Name: "uinput", OK: false, Warning: true,
		Detail: "cannot open /dev/uinput (a user-run ydotoold will fail to start)",
		Fix:    "add your user to the 'input' group and add udev rule KERNEL==\"uinput\", GROUP=\"input\", MODE=\"0660\", then re-login; or use your distro ydotoold system unit"}, true
}

// ensureYdotoold installs+starts a systemd --user ydotoold unit when running
// on Wayland with ydotool present but no daemon socket. No-op elsewhere.
func ensureYdotoold(w io.Writer, home string) {
	if !inject.OnWayland() || which("ydotool") == "" || ydotoolSocket() != "" {
		return
	}
	daemon := which("ydotoold")
	if daemon == "" {
		daemon = "ydotoold"
	}
	unitDir := filepath.Join(home, ".config/systemd/user")
	if err := os.MkdirAll(unitDir, 0o755); err != nil {
		fmt.Fprintf(w, "ydotoold: %v\n", err)
		return
	}
	// User unit runs as the login user, so ydotoold needs access to
	// /dev/uinput (input group / udev rule, see doctor's uinput check).
	unit := fmt.Sprintf(`[Unit]
Description=ydotoold (uinput daemon for ydotool)

[Service]
ExecStart=%s
Restart=on-failure
RestartSec=2

[Install]
WantedBy=default.target
`, daemon)
	path := filepath.Join(unitDir, "ydotool.service")
	if err := os.WriteFile(path, []byte(unit), 0o644); err != nil {
		fmt.Fprintf(w, "ydotoold: %v\n", err)
		return
	}
	run := func(args ...string) {
		_ = exec.Command("systemctl", args...).Run()
	}
	run("--user", "daemon-reload")
	run("--user", "enable", "--now", "ydotool.service")
	fmt.Fprintf(w, "ydotoold: installed user unit (%s)\n", path)
}

func installService(w io.Writer, home string) error {
	unitDir := filepath.Join(home, ".config/systemd/user")
	if err := os.MkdirAll(unitDir, 0o755); err != nil {
		return err
	}
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	unit := fmt.Sprintf(`[Unit]
Description=agent-voice: push-to-talk voice for CLI agents
After=graphical-session.target sound.target

[Service]
ExecStart=%s
Restart=on-failure
RestartSec=3

[Install]
WantedBy=graphical-session.target
`, bin)
	path := filepath.Join(unitDir, "agent-voice.service")
	if err := os.WriteFile(path, []byte(unit), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(w, "service: wrote %s\n", path)
	run := func(args ...string) {
		cmd := exec.Command("systemctl", args...)
		cmd.Env = append(os.Environ(), "XDG_RUNTIME_DIR="+os.Getenv("XDG_RUNTIME_DIR"))
		_ = cmd.Run()
	}
	run("--user", "daemon-reload")
	run("--user", "enable", "agent-voice.service")
	fmt.Fprintln(w, "service: enabled (start with: systemctl --user start agent-voice)")
	return nil
}

// DefaultConfigTOML is the config written by `agent-voice setup`.
// Kept in sync with config.example.toml at the repo root.
func DefaultConfigTOML() string {
	home, _ := os.UserHomeDir()
	return fmt.Sprintf(`# agent-voice configuration
whisper_url = "http://127.0.0.1:8080"
project_dir = ""
permission_mode = "bypass"

[keys]
capslock = "KEY_CAPSLOCK"
spacebar = "KEY_SPACE"

[stt]
model_path = "%s"
server_bin = "%s"
accent_prompt = ""
backend = "auto"
language = "en"
command = ""
base_url = "https://api.openai.com/v1"
model = "whisper-1"
api_key = ""

[tts]
bin = "%s"
voice = "%s"
player = "paplay"

[tray]
enabled = true

[audio]
source = ""
`,
		filepath.Join(home, "tools/models/ggml-tiny.en-q8_0.bin"),
		filepath.Join(home, "tools/whisper.cpp/build/bin/whisper-server"),
		filepath.Join(home, "tools/piper/piper"),
		filepath.Join(home, "tools/voices/en_US-lessac-medium.onnx"),
	)
}
