# Agent install runbook

Canonical procedure for installing agent-voice. Written for AI agents but
works for humans too. Everything is idempotent — safe to re-run.

## 0. Check platform support

Supported today: **Linux** (X11 fully; Wayland partially — ydotool/wtype
injection). macOS has a CGEvent text injector (`internal/inject`, built with
`CGO_ENABLED=1`, needs Accessibility permission for the terminal), but hotkey
capture (evdev) and audio capture are Linux-only, so the full daemon does not
run on macOS yet. Windows is not supported yet; if `uname` is neither Linux nor
Darwin, stop and tell the user.

## 1. Get the binary

Preferred, in order:

```bash
# a) release binary (once published): download from GitHub Releases
go install github.com/Afkhomie/agent-voice/cmd/agent-voice@latest   # needs Go
# c) from source:
git clone https://github.com/Afkhomie/agent-voice && cd agent-voice
go build -o agent-voice ./cmd/agent-voice
```

Put the binary on PATH (`/usr/local/bin` needs sudo — if you can't sudo, add
the repo dir or `~/.local/bin` to PATH and say what you did).

## 2. Install dependencies

`agent-voice doctor` lists everything missing with a `fix:` hint per check.
Minimum for dictation:

- `whisper-server` — build from https://github.com/ggml-org/whisper.cpp
  (`cmake -B build && cmake --build build -j2`), or any
  OpenAI-compatible STT endpoint via `stt.backend = "remote"`.
- a recorder: `pw-record` (pipewire) or `parec`/`arecord` (sox)
- an injector: `xdotool` on X11; `ydotool`+`ydotoold` or `wtype` on Wayland;
  on macOS, the built-in CGEvent backend (no binary to install)
- evdev access: user must be in the `input` group
  (`sudo usermod -aG input $USER`, then re-login). Without this the hotkeys
  won't fire — this is the #1 install failure.

Optional: `piper` + a voice model for voice-mode TTS.

If a dependency needs sudo or a package install, **do not run it** — print the
exact command and let the user approve/run it.

## 3. Configure

```bash
agent-voice setup          # writes ~/.config/agent-voice/config.toml,
                           # downloads ggml-tiny.en-q8_0.bin if absent
agent-voice setup --service  # optional systemd --user unit
```

Edit `~/.config/agent-voice/config.toml` only if doctor reports a path that
differs from the defaults (e.g. whisper.cpp built elsewhere, remote STT).

## 4. Verify

```bash
agent-voice doctor         # exit 0 = ready (warnings OK)
agent-voice                # foreground smoke test; expect "agent-voice started"
```

Real test: focus a text field, hold CapsLock, say something, release — text
should appear. Double-tap Spacebar toggles voice mode (needs `devin acp` +
piper; skip if the user only wants dictation).

## 5. Report back

Tell the user: what was installed where, which doctor warnings remain (if any),
how to start/stop (`agent-voice`, or `systemctl --user start agent-voice`),
and the hotkeys (CapsLock dictation, Space double-tap voice mode).
