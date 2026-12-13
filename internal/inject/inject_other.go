//go:build !darwin || !cgo

package inject

import (
	"fmt"
	"runtime"
)

// Non-macOS (or no-cgo) stub: the CGEvent backend only exists on darwin
// builds with cgo enabled. Returning a clear error here lets the package
// cross-compile for darwin with CGO_ENABLED=0 instead of failing to link.

func cgEventAvailable() error {
	return fmt.Errorf("cgevent backend requires macOS built with CGO_ENABLED=1 (GOOS=%s); "+
		"build with: CGO_ENABLED=1 GOOS=darwin go build ./cmd/agent-voice", runtime.GOOS)
}

func cgTypeChunk([]uint16) error { return cgEventAvailable() }

func cgPressKey(uint16) error { return cgEventAvailable() }
