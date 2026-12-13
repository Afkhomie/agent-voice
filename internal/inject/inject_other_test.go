//go:build !darwin || !cgo

package inject

import (
	"context"
	"strings"
	"testing"
)

// On Linux (and in CGO_ENABLED=0 darwin builds) selecting the cgevent
// backend must fail with an actionable error instead of silently
// dropping keystrokes.
func TestCGEventBackendErrorsWithoutMacOS(t *testing.T) {
	t.Setenv("AGENT_VOICE_INJECT", "cgevent")
	ctx := context.Background()

	if err := CGEventAvailable(); err == nil || !strings.Contains(err.Error(), "requires macOS") {
		t.Fatalf("CGEventAvailable err = %v", err)
	}
	if err := TypeText(ctx, "hello"); err == nil || !strings.Contains(err.Error(), "requires macOS") {
		t.Fatalf("TypeText err = %v", err)
	}
	if err := Key(ctx, "Return"); err == nil || !strings.Contains(err.Error(), "requires macOS") {
		t.Fatalf("Key err = %v", err)
	}
	if err := EraseSpaces(ctx, 2); err == nil || !strings.Contains(err.Error(), "requires macOS") {
		t.Fatalf("EraseSpaces err = %v", err)
	}
}
