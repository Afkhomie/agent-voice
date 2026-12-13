---
name: agent-voice
description: Install and configure agent-voice — local push-to-talk speech-to-text for CLI coding agents (Devin, Claude Code, Codex, etc.). Use when the user asks to install agent-voice, set up voice dictation/PTT for their CLI agent, or fix an agent-voice install.
---

# agent-voice install skill

agent-voice is a single Go binary that adds push-to-talk voice input to CLI
coding agents. Hold CapsLock, speak, release — Whisper transcribes locally and
the text is typed into whatever terminal window is focused. Works with any CLI
agent; no per-agent config needed for dictation.

## Install procedure

Read and follow `docs/agent-install.md` in the repo — it is the canonical
runbook and covers platform checks, binary install, dependencies, config,
verification, and what to report.

Quick path:

```bash
git clone https://github.com/Afkhomie/agent-voice && cd agent-voice
go build -o agent-voice ./cmd/agent-voice
agent-voice setup
agent-voice doctor        # must exit 0 (warnings acceptable)
```

## Rules

- Non-interactive only. Never prompt the user; report commands that need sudo
  or package installs instead of running them.
- Linux only today (X11 best; Wayland via ydotool or wtype, compositor limits in `docs/wayland.md`). Say so plainly on other OSes.
- Verify with `agent-voice doctor` before claiming success.
- Dictation types into the focused window — do NOT edit the user's agent
  config files for basic setup.
- Optional extras the user may want afterwards: `agent-voice setup --service`
  (systemd user unit), piper for voice-mode TTS, remote STT via
  `stt.backend = "remote"`.
