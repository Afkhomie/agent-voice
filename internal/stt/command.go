package stt

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// TranscribeCommand runs a user-supplied shell command for STT. The wav
// path is appended as the final argument (properly quoted). stdout is the
// transcript; stderr is captured for error reporting. This is the escape
// hatch for third-party/local engines (vosk, whisper-cli, cloud CLIs...).
func TranscribeCommand(ctx context.Context, command, wavPath, language string) (string, error) {
	if strings.TrimSpace(command) == "" {
		return "", errors.New("stt command backend: empty command")
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command+` "$1"`, "agent-voice-stt", wavPath)
	if language != "" {
		cmd.Env = append(cmd.Environ(), "STT_LANGUAGE="+language)
	}
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return "", errors.New(strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
