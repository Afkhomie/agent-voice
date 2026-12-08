package tray

import (
	"context"
	"log"

	"github.com/remko/go-sni"

	"github.com/Afkhomie/agent-voice/internal/orchestrator"
)

var stateIcons = map[orchestrator.State]struct{ icon, tip string }{
	orchestrator.StateIdle:            {"dialog-information", "agent-voice: idle"},
	orchestrator.StateDictating:       {"media-record", "agent-voice: dictating (release capslock)"},
	orchestrator.StateDictationLocked: {"media-record", "agent-voice: dictating LOCKED (tap capslock to send)"},
	orchestrator.StateVoiceListening:  {"audio-input-microphone", "agent-voice: voice mode - listening"},
	orchestrator.StateVoiceThinking:   {"emblem-synchronizing", "agent-voice: devin is thinking"},
	orchestrator.StateVoiceSpeaking:   {"audio-speakers", "agent-voice: speaking"},
}

// Run shows a tray icon reflecting orchestrator state until ctx ends.
func Run(ctx context.Context, stateCh <-chan orchestrator.State) {
	item, err := sni.NewItem(sni.ItemConfig{
		Category: "ApplicationStatus",
		ID:       "agent-voice",
		Title:    "agent-voice",
		Status:   "Active",
		Icon:     sni.Icon{Name: "dialog-information"},
		Tooltip:  sni.Tooltip{Title: "agent-voice", Text: "idle"},
	})
	if err != nil {
		log.Printf("tray: %v (continuing without tray)", err)
		return
	}
	defer item.Close()

	item.Activate = func(x, y int) {}

	defer func() {
		if r := recover(); r != nil {
			log.Printf("tray: %v (no StatusNotifier host, continuing without tray)", r)
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case st := <-stateCh:
			m, ok := stateIcons[st]
			if !ok {
				continue
			}
			func() {
				defer func() { _ = recover() }()
				item.SetIcon(sni.Icon{Name: m.icon})
				item.SetTooltip(sni.Tooltip{Title: "agent-voice", Text: m.tip})
			}()
		}
	}
}
