// VesperNet PPP Bridge - Modem Sound Effects
// Copyright (C) 2025 Christian "fogWraith" Bergman
// GNU General Public License v3

package modem

import (
	"github.com/fogWraith/crossbridge-go/internal/audio"
)

// SoundPlayer handles modem sound playback
type SoundPlayer struct {
	player       *audio.Player
	volume       float64
	connectSpeed int
	enabled      bool
}

// NewSoundPlayer creates a new sound player
func NewSoundPlayer(enabled bool, volume float64, connectSpeed int) *SoundPlayer {
	if !enabled {
		return &SoundPlayer{enabled: false}
	}

	player, err := audio.NewPlayer()
	if err != nil {
		// Sound playback not available, disable
		return &SoundPlayer{enabled: false}
	}

	return &SoundPlayer{
		player:       player,
		volume:       volume,
		connectSpeed: connectSpeed,
		enabled:      true,
	}
}

// profileFromSpeed returns the appropriate modem profile based on connection speed
func profileFromSpeed(speed int) audio.ModemProfile {
	switch {
	case speed <= 300:
		return audio.ProfileV21
	case speed <= 2400:
		return audio.ProfileV22bis
	case speed <= 14400:
		return audio.ProfileV32bis
	case speed <= 33600:
		return audio.ProfileV34
	default:
		return audio.ProfileV90
	}
}

// PlayDialSequence plays the dial tone, DTMF digits, ringback, and modem handshake
// This blocks until playback completes so the vintage computer doesn't connect
// before the modem sounds finish playing
func (sp *SoundPlayer) PlayDialSequence(phoneNumber string) {
	if !sp.enabled || sp.player == nil {
		return
	}

	cfg := &audio.HandshakeConfig{
		Profile:         profileFromSpeed(sp.connectSpeed),
		PhoneNumber:     phoneNumber,
		IncludeDialTone: true,
		IncludeRinging:  true,
	}

	samples := audio.GenerateHandshake(cfg)

	// Apply volume
	for i := range samples {
		samples[i] *= sp.volume
	}

	sp.player.SetVolume(1.0) // Volume already applied
	sp.player.PlaySamples(samples)
}

// Stop stops any currently playing audio
func (sp *SoundPlayer) Stop() {
	if sp.player != nil {
		sp.player.Stop()
	}
}

// Close releases audio resources
func (sp *SoundPlayer) Close() {
	if sp.player != nil {
		sp.player.Stop()
		sp.player.Close()
	}
}
