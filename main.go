// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/fogWraith/crossbridge-go/internal/audio"
	"github.com/fogWraith/crossbridge-go/internal/bridge"
	"github.com/fogWraith/crossbridge-go/internal/config"
	"github.com/fogWraith/crossbridge-go/internal/ui"
)

const version = "2.0.3"

func main() {
	// Get default config path for help text
	defaultConfigPath, err := config.GetDefaultConfigPath()
	if err != nil {
		defaultConfigPath = "(unable to determine)"
	}

	// Command line flags
	headless := flag.Bool("headless", false, "Run in headless/CLI mode (no GUI)")
	configPath := flag.String("config", "", "Path to config file\n(default: "+defaultConfigPath+")")
	showVersion := flag.Bool("version", false, "Show version and exit")
	debug := flag.Bool("debug", false, "Enable debug logging")
	playModem := flag.String("play", "", "Play modem sounds and exit\n(V.21, V.22bis, V.32bis, V.34, V.90, V.92)")
	modemVolume := flag.Float64("volume", 0.7, "Volume for modem sounds (0.0 to 1.0)")
	exportWav := flag.String("export", "", "Export modem sounds to WAV file instead of playing")

	flag.Parse()

	if *showVersion {
		fmt.Printf("VesperNet Crossbridge v%s\n", version)
		os.Exit(0)
	}

	// Play modem sounds mode
	if *playModem != "" {
		playModemSounds(*playModem, *modemVolume, *exportWav)
		os.Exit(0)
	}

	// Determine config path
	cfgPath := *configPath
	if cfgPath == "" {
		var err error
		cfgPath, err = config.GetDefaultConfigPath()
		if err != nil {
			log.Fatalf("Failed to get config path: %v", err)
		}
	}

	if *headless {
		runHeadless(cfgPath, *debug)
	} else {
		runGUI(cfgPath)
	}
}

func runGUI(configPath string) {
	app := ui.NewApp(configPath)
	app.Run()
}

func runHeadless(configPath string, debug bool) {
	log.Printf("VesperNet PPP Bridge v%s starting (headless mode)", version)
	log.Printf("Using config: %s", configPath)

	// Load or create config
	cfg, err := config.LoadOrCreateConfig(configPath)
	if err != nil {
		log.Fatalf("Failed to load config from %s: %v", configPath, err)
	}

	// Validate required fields
	if cfg.Device == "" {
		log.Fatal("Error: Serial device not configured. Please edit config file and set 'device' field.")
	}
	if cfg.Username == "" || cfg.Password == "" {
		log.Fatal("Error: Username and password not configured. Please edit config file.")
	}

	// Override debug if flag set
	if debug {
		cfg.Debug = true
	}

	// Setup logging
	if cfg.Debug {
		log.SetFlags(log.LstdFlags | log.Lshortfile)
	}

	// Create bridge config
	bridgeConfig := config.DefaultBridgeConfig(cfg)

	// Create bridge
	pppBridge := bridge.NewPPPBridge(bridgeConfig)

	// Handle signals for graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		log.Println("Received shutdown signal")
		pppBridge.Stop()
	}()

	// Run bridge
	var runErr error
	if cfg.EmulateModem {
		log.Println("Running in modem emulation mode")
		runErr = pppBridge.RunModemEmulation()
	} else {
		log.Println("Running in direct bridge mode")
		runErr = pppBridge.RunDirectBridge()
	}

	if runErr != nil {
		log.Fatalf("Bridge failed: %v", runErr)
	}

	log.Println("Bridge stopped")
}

func playModemSounds(profile string, volume float64, exportPath string) {
	// Normalize profile name
	profile = strings.ToUpper(strings.TrimSpace(profile))

	// Map common variations to canonical names
	profileMap := map[string]audio.ModemProfile{
		"V.21":    audio.ProfileV21,
		"V21":     audio.ProfileV21,
		"300":     audio.ProfileV21,
		"V.22BIS": audio.ProfileV22bis,
		"V22BIS":  audio.ProfileV22bis,
		"V.22":    audio.ProfileV22bis,
		"V22":     audio.ProfileV22bis,
		"2400":    audio.ProfileV22bis,
		"V.32BIS": audio.ProfileV32bis,
		"V32BIS":  audio.ProfileV32bis,
		"V.32":    audio.ProfileV32bis,
		"V32":     audio.ProfileV32bis,
		"14400":   audio.ProfileV32bis,
		"V.34":    audio.ProfileV34,
		"V34":     audio.ProfileV34,
		"33600":   audio.ProfileV34,
		"V.90":    audio.ProfileV90,
		"V90":     audio.ProfileV90,
		"V.92":    audio.ProfileV92,
		"V92":     audio.ProfileV92,
		"56K":     audio.ProfileV90,
		"56000":   audio.ProfileV90,
	}

	modemProfile, ok := profileMap[profile]
	if !ok {
		fmt.Printf("Unknown modem profile: %s\n", profile)
		fmt.Println("Available profiles: V.21, V.22bis, V.32bis, V.34, V.90, V.92")
		os.Exit(1)
	}

	fmt.Printf("VesperNet Crossbridge v%s - Modem Sound Player\n", version)
	fmt.Printf("Generating %s handshake sequence...\n", modemProfile)
	fmt.Printf("Volume: %.0f%%\n\n", volume*100)

	// Generate handshake
	cfg := audio.DefaultHandshakeConfig()
	cfg.Profile = modemProfile

	fmt.Println("Generating audio...")
	samples := audio.GenerateHandshake(cfg)

	// Apply volume
	for i := range samples {
		samples[i] *= volume
	}

	duration := float64(len(samples)) / float64(audio.SampleRate)
	fmt.Printf("Duration: %.1f seconds\n", duration)

	// Export to WAV if requested
	if exportPath != "" {
		fmt.Printf("Exporting to %s...\n", exportPath)
		if err := exportWavFile(exportPath, samples); err != nil {
			log.Fatalf("Export failed: %v", err)
		}
		fmt.Println("Done!")
		return
	}

	// Otherwise play
	fmt.Println("Playing...")
	player, err := audio.NewPlayer()
	if err != nil {
		log.Fatalf("Failed to create audio player: %v", err)
	}
	player.SetVolume(1.0) // Volume already applied to samples

	if err := player.PlaySamples(samples); err != nil {
		log.Fatalf("Playback failed: %v", err)
	}

	fmt.Println("Done!")
}

// exportWavFile exports samples to a WAV file
func exportWavFile(path string, samples []float64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	sampleRate := uint32(audio.SampleRate)
	numSamples := uint32(len(samples))
	byteRate := sampleRate * 2 // 16-bit mono
	dataSize := numSamples * 2

	// Write WAV header
	f.Write([]byte("RIFF"))
	binary.Write(f, binary.LittleEndian, uint32(36+dataSize))
	f.Write([]byte("WAVE"))

	// fmt chunk
	f.Write([]byte("fmt "))
	binary.Write(f, binary.LittleEndian, uint32(16))     // Chunk size
	binary.Write(f, binary.LittleEndian, uint16(1))      // Audio format (PCM)
	binary.Write(f, binary.LittleEndian, uint16(1))      // Num channels
	binary.Write(f, binary.LittleEndian, sampleRate)     // Sample rate
	binary.Write(f, binary.LittleEndian, byteRate)       // Byte rate
	binary.Write(f, binary.LittleEndian, uint16(2))      // Block align
	binary.Write(f, binary.LittleEndian, uint16(16))     // Bits per sample

	// data chunk
	f.Write([]byte("data"))
	binary.Write(f, binary.LittleEndian, dataSize)

	// Write samples
	for _, s := range samples {
		// Clamp
		if s > 1.0 {
			s = 1.0
		}
		if s < -1.0 {
			s = -1.0
		}
		val := int16(s * 32767)
		binary.Write(f, binary.LittleEndian, val)
	}

	return nil
}
