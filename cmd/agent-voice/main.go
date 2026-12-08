package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Afkhomie/agent-voice/internal/config"
	"github.com/Afkhomie/agent-voice/internal/keys"
	"github.com/Afkhomie/agent-voice/internal/orchestrator"
	"github.com/Afkhomie/agent-voice/internal/setup"
	"github.com/Afkhomie/agent-voice/internal/tray"
)

func main() {
	// subcommands: setup | doctor — everything else runs the daemon
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "setup":
			withService := len(os.Args) > 2 && os.Args[2] == "--service"
			if err := setup.RunSetup(os.Stdout, withService); err != nil {
				log.Fatalf("setup: %v", err)
			}
			return
		case "doctor":
			jsonOut := len(os.Args) > 2 && os.Args[2] == "--json"
			os.Exit(setup.PrintDoctor(os.Stdout, jsonOut))
		}
	}

	configPath := flag.String("config", "", "path to config.toml")
	debugKeys := flag.Bool("debug-keys", false, "log raw key events")
	flag.Parse()

	if *configPath == "" {
		home, _ := os.UserHomeDir()
		*configPath = filepath.Join(home, ".config", "agent-voice", "config.toml")
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	orch := orchestrator.New(orchestrator.Deps{
		WhisperURL:     cfg.WhisperURL,
		WhisperBin:     cfg.STT.ServerBin,
		WhisperModel:   cfg.STT.ModelPath,
		AccentPrompt:   cfg.STT.AccentPrompt,
		STTBackend:     cfg.STT.Backend,
		STTCommand:     cfg.STT.Command,
		STTLanguage:    cfg.STT.Language,
		STTBaseURL:     cfg.STT.BaseURL,
		STTModel:       cfg.STT.Model,
		STTAPIKey:      cfg.STT.APIKey,
		PiperBin:       cfg.TTS.Bin,
		PiperVoice:     cfg.TTS.Voice,
		PiperPlayer:    cfg.TTS.Player,
		ProjectDir:     cfg.ProjectDir,
		PermissionMode: cfg.PermissionMode,
		AudioSource:    cfg.Audio.Source,
		VoiceEnabled:   cfg.Voice.Enabled,
		Keys:           keys.MachineConfig{},
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.Tray.Enabled {
		go tray.Run(ctx, orch.StateCh())
	}
	log.Printf("agent-voice started (project=%s source=%q)", cfg.ProjectDir, cfg.Audio.Source)
	if err := orch.Run(ctx, *debugKeys); err != nil {
		log.Fatalf("run: %v", err)
	}
}
