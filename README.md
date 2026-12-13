# agent-voice

Push-to-talk voice input for CLI coding agents. Hold a hotkey, speak, release — local transcription is typed into whatever prompt is focused. Works with Devin CLI, Claude Code, Codex, OpenCode, Aider, or anything in a terminal.

Local-first: no API keys, no cloud, no subscription. Single Go binary.

## features

- **Dictation (agent-agnostic)** — CapsLock hold-to-talk (or configured key). Text is typed + submitted into the focused window. Works with any CLI agent or text field because it operates at the input layer, not the agent layer.
- **Voice mode (Devin CLI)** — double-tap Spacebar toggles a hands-free conversation with your Devin session over `devin acp`, with piper TTS readback. Optional — disable with `voice.enabled = false`.
- **Pluggable STT** — whisper.cpp server, any OpenAI-compatible transcription API, or **any shell command** via `stt.backend = "command"` (vosk, whisper-cli, cloud CLIs, your own script).
- **Multi-language** — `[stt] language` for whisper backends; `STT_LANGUAGE` env for command backends.
- **Linux-native** — X11 (xdotool) and Wayland (ydotool/uinput) injection, evdev hotkeys, PipeWire/ALSA capture, systemd user service, tray indicator.
- **macOS injector** — CGEvent text injection into the focused window (build with `CGO_ENABLED=1`; requires Accessibility permission for the terminal). Hotkey capture and audio capture are still Linux-only, so full dictation on macOS needs those ports.

## install

```bash
npx @masterafk/agent-voice setup     # writes config, downloads model, optional --service
npx @masterafk/agent-voice doctor    # verifies every dependency
```

Or from source:

```bash
git clone https://github.com/Afkhomie/agent-voice
cd agent-voice && go build -o agent-voice ./cmd/agent-voice
./agent-voice setup && ./agent-voice doctor
```

## requirements

- Linux (X11 or Wayland), user in `input` group for evdev hotkeys
- whisper.cpp `whisper-server` + ggml model (for the default local backend), or any STT backend you configure
- piper + voice model (only needed for voice mode TTS)
- xdotool (X11) or ydotool/ydotoold (Wayland), pw-record/parec, paplay/pw-play
- macOS: no extra injector binary; grant Accessibility permission to the terminal running agent-voice

## config

`~/.config/agent-voice/config.toml` — hotkeys, STT backend/model/language, TTS, audio source, voice mode toggle. See `config.example.toml` and `docs/agent-install.md`.

Any microphone source works: PipeWire sources, raw ALSA devices (`plughw:...`), phone mics streaming over the network, USB mics.

## for AI agents

If a user asks their coding agent to install agent-voice, point them at `AGENTS.md` — it contains the exact runbook (`setup`/`doctor` are non-interactive by design). An installable skill is at `skills/agent-voice/SKILL.md` (`npx skills add Afkhomie/agent-voice`).

## status

v0.1.x — dictation is solid on Linux. Voice mode is Devin CLI only. The macOS CGEvent injector is built; the Windows injector is planned, not built. PRs welcome, especially for other agents' adapters and new platforms.

## license

MIT
