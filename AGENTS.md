# agent-voice

Push-to-talk voice input for CLI coding agents (Devin CLI, Claude Code, Codex,
Gemini CLI, Aider, OpenCode — anything in a terminal). Hold a hotkey, speak,
release: local Whisper transcription is typed into the focused prompt.
Optional voice mode converses with a Devin session over `devin acp`.

Single Go binary. Linux-first (X11 + Wayland); macOS injector is CGEvent (built, darwin+cgo), Windows injector planned.
Local STT by default (whisper.cpp); optional OpenAI-compatible remote backend.
No paid APIs required.

## If you are an AI agent asked to install this

You are reading this because a user asked you to install agent-voice for them.
Follow `docs/agent-install.md` exactly — it is the canonical runbook. Short
version:

```bash
git clone https://github.com/Afkhomie/agent-voice
cd agent-voice

# build (needs Go 1.24+; or use a release binary if one exists)
go build -o agent-voice ./cmd/agent-voice
sudo install -m755 agent-voice /usr/local/bin/agent-voice   # or keep in repo + PATH

agent-voice setup            # writes config, downloads whisper model
agent-voice doctor           # verifies every dependency; fix what it reports
agent-voice setup --service  # optional: systemd --user unit
```

Rules for agents installing this:

- **Never prompt the user interactively.** `setup`/`doctor` are non-interactive
  by design; anything needing privileges (e.g. `input` group) gets reported,
  not attempted — tell the user the exact command instead.
- **Verify before declaring done.** `agent-voice doctor` must exit 0 (warnings
  are OK). Optionally run `agent-voice` in the foreground and confirm it logs
  `agent-voice started`.
- **Dictation needs no per-agent config** — it types into whatever window is
  focused. Do not modify the user's agent settings unless they ask for
  agent-specific extras (e.g. a statusline snippet).
- Respect the user's OS: on Wayland injectors differ (ydotool/wtype), on
  Windows/macOS the daemon is not supported yet — say so instead of guessing.

## Repo layout

- `cmd/agent-voice` — daemon + `setup`/`doctor` subcommands
- `internal/keys` — evdev key state machine (CapsLock dictation, Space voice)
- `internal/audio` — recording + VAD endpointing
- `internal/stt` — whisper-server HTTP, whisper-cli, OpenAI-compatible backends
- `internal/tts` — piper TTS + sentence splitter
- `internal/inject` — text injection: X11 (xdotool), Wayland/uinput (ydotool), macOS (CGEvent)
- `internal/acp`, `internal/devin`, `internal/switcher` — `devin acp` bridge,
  session discovery, TUI↔voice switching
- `internal/tray` — SNI tray indicator (idle/listening/thinking/speaking)
- `internal/setup` — install + doctor logic
- `docs/` — install guide, implementation plan
- `skills/agent-voice/` — installable agent skill (`npx skills add`)

## Contributing

Keep it lean: stdlib + the four deps in `go.mod` only unless justified.
Tests live next to code (`*_test.go`); run `go test ./...` before committing.
