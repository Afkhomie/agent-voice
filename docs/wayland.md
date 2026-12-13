# Wayland support

agent-voice types into the focused window by simulating keystrokes. On X11
that is settled (xdotool/XTEST). On Wayland there is no single supported
path: each compositor decides which input-synthesis mechanisms it exposes,
and the options differ a lot between GNOME, KDE, and wlroots-based setups.
This page records what the code does, what to expect per compositor, and
the manual checks to run on a real session.

## Backend selection

`internal/inject.Backend()` resolves one backend, in this order:

1. `AGENT_VOICE_INJECT=ydotool|wtype|xdotool` override, when set.
2. **ydotool** when the client is installed and a ydotoold socket exists
   (`$XDG_RUNTIME_DIR/.ydotool_socket` for a user unit, or
   `/tmp/.ydotool_socket` for a distro system unit).
3. **wtype** when running on Wayland (`WAYLAND_DISPLAY` set, or
   `XDG_SESSION_TYPE=wayland`) and wtype is installed.
4. **xdotool** otherwise.

`agent-voice doctor` grades the same resolved backend, so it cannot report
OK for a tool the daemon will not drive in the current session.

## Backend properties

- **ydotool (uinput)** creates a virtual keyboard at the kernel level.
  The compositor sees events indistinguishable from physical hardware, so
  it works regardless of compositor policy. Costs: ydotoold must be
  running, and it must be able to open `/dev/uinput`. That permission
  varies by distro: some ship a udev rule granting the `input` group,
  others require the distro ydotoold system unit running as root.
  `agent-voice setup` installs a user unit on Wayland when ydotool is
  present and no socket exists; the generated unit uses the ydotoold
  found on PATH. Doctor reports a separate `uinput` check when ydotool is
  installed, no socket exists, and `/dev/uinput` is not accessible.
- **wtype (virtual-keyboard protocol)** uses
  `zwp_virtual_keyboard_v1`. It needs no daemon and no special device
  permissions, but the compositor must implement the protocol.
- **xdotool (XTEST)** is X11 only. Under Wayland it runs over XWayland and
  reaches X11 windows only; native Wayland clients never see the events.

## Compositor expectations

These are protocol-level expectations, not results from a test lab. Run
the checklist below on your compositor and treat deviations as bugs to
report with the compositor name and version.

| Compositor | ydotool/uinput | wtype | xdotool |
| --- | --- | --- | --- |
| GNOME (Mutter) | works, compositor-independent | does not work: Mutter does not implement the virtual-keyboard protocol | XWayland windows only |
| KDE Plasma (KWin) | works, compositor-independent | expected to work (KWin implements virtual-keyboard); verify locally | XWayland windows only |
| sway and other wlroots compositors | works if `/dev/uinput` is accessible | works (wlroots implements the protocol) | XWayland windows only |
| X11 session | works | not applicable | works |

Practical consequences:

- On GNOME, ydotool is the only working option. Doctor fails the injector
  check for a wtype-only GNOME setup instead of reporting OK.
- On wlroots compositors, wtype is the lowest-friction option (no daemon,
  no `/dev/uinput` permission needed).
- A Wayland session whose terminal is an XWayland app will appear to work
  with xdotool while native Wayland apps receive nothing. Doctor fails
  that configuration unless xdotool was forced deliberately with
  `AGENT_VOICE_INJECT=xdotool`, in which case it warns.

## Known gaps and limits

- Injection only reaches the currently focused surface. Synthetic events
  are not delivered to background windows on any backend.
- Lock screens and secure-entry prompts may reject or ignore synthetic
  input depending on compositor policy. uinput events look like hardware
  input; virtual-keyboard events may be treated differently. Test on your
  setup before relying on dictation into password fields.
- ydotoold socket location varies: user units use
  `$XDG_RUNTIME_DIR/.ydotool_socket`, distro system units commonly use
  `/tmp/.ydotool_socket`. Both are probed. A stale socket file left by a
  dead daemon can make detection succeed while typing fails; restart
  ydotoold in that case.
- Without `XDG_RUNTIME_DIR` (some service contexts), detection falls back
  to the `/tmp` socket only.
- Evdev hotkeys (CapsLock/Space) read `/dev/input/event*` directly and
  work the same on X11 and Wayland, but still need `input` group access
  (takes effect after re-login).
- Non-ASCII text: ydotool type and xdotool type handle Unicode; wtype
  types via stdin (`wtype -d 12 -`) in this codebase, which handles
  Unicode text as well. Verify with a non-English dictation sample.

## Manual verification checklist

Run on a real Wayland session and record the compositor and version with
the results:

1. `agent-voice doctor` - injector check should name the backend that
   will be used and the session type (`[wayland]`).
2. Backend smoke tests directly, before involving dictation:
   - ydotool: `printf 'test\n' | ydotool type -f -` in a focused native
     Wayland terminal.
   - wtype: `wtype -k Return`, then `printf 'test\n' | wtype -` (where
     the compositor supports it).
   - xdotool: `xdotool type test` (expected to land only in XWayland
     windows on Wayland).
3. Dictation end to end: focus a native Wayland terminal (not XWayland),
   hold CapsLock, speak a short sentence including punctuation, release.
   Text plus Enter should arrive.
4. Repeat step 3 in an XWayland window to confirm the boundary in
   section "Backend properties".
5. CapsLock normalization: enable CapsLock, dictate, confirm the injected
   text is not uppercased (agent-voice toggles Caps_Lock first).
6. Restart check: reboot or re-login, confirm the ydotoold user unit (if
   used) came back and `agent-voice doctor` still passes the injector
   check.

## Verification status

The backend selection, wtype command forms, and doctor grading are
covered by unit tests using fake `ydotool`/`wtype`/`xdotool` binaries
(`internal/inject`, `internal/setup`). No live GNOME/KDE session was
available in the environment where this change was written, so the
compositor table above is protocol-level expectation plus the known
Mutter limitation, not a claim of tested coverage on every compositor.
Results from the checklist above, per compositor, are the missing piece
this issue asks for; please attach them to the issue when you run it.
