# Adding a voice-mode agent adapter

Push-to-talk dictation types into the focused window and does not need an
adapter. A voice-mode adapter is different: it discovers and attaches to a
coding session so agent-voice can send prompts and speak the replies. Devin CLI
is currently the only voice-mode backend. There is no adapter registry or
configuration-only way to add another backend.

## Configuration

The existing settings are `project_dir` (the working directory for voice
sessions), `permission_mode` (currently forwarded to Devin), and
`[voice].enabled`. These are defined in
[`internal/config/config.go`](../internal/config/config.go) and passed to the
orchestrator by [the CLI](../cmd/agent-voice/main.go). If adding a backend
selector, extend both the config and [example config](../config.example.toml),
and preserve Devin for existing configs. Keep each backend's permission
settings scoped to that backend; don't assume permission modes are equivalent.

## Discover and hand off a session

Use the agent's supported session listing, scoped to the configured project
directory. Return a stable session ID, working directory, and last-activity
time; distinguish an empty list from a discovery error.
[Devin discovery](../internal/devin/sessions.go) uses `devin list --format json`
and uses live lock information to avoid selecting a busy session as idle.

[The switcher](../internal/switcher/switcher.go) attaches to a known session or
lets the caller start one when none is available. A new backend should attach
to an active terminal session only if it can identify it unambiguously and
handoff is supported. Otherwise select an idle session or explicitly start a
new one. On exit, close the voice connection and restore a terminal session
only if the switcher actually closed it.

## Transport contract

Follow [the current ACP client](../internal/acp/client.go) and
[its orchestrator caller](../internal/orchestrator/orchestrator.go) as the
reference. The backend must initialize the transport, load a known session or
create a new one in the project directory, send a prompt to the selected
session, surface streamed reply text, report completion or errors, and clean
up on cancellation or exit. The ACP implementation uses `initialize`,
`session/load`, `session/new`, `session/prompt`, and `session/update`.
A non-ACP transport should provide the same observable behavior without
changing dictation, STT, or TTS.

Use fixture or fake-client tests for project filtering, no-session and error
cases, streamed replies, cancellation, and cleanup. Run `go test ./...`
before submitting changes.
