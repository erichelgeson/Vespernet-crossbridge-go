// VesperNet PPP Bridge - Audio Player
// Copyright (C) 2025 Christian "fogWraith" Bergman
// GNU General Public License v3

package audio

import (
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

const (
	SampleRate   = 44100
	ChannelCount = 1 // Mono
	BitDepth     = 2 // 16-bit (2 bytes per sample)
)

// Shared audio context - oto only allows one context per process
var (
	sharedContext     *oto.Context
	sharedContextOnce sync.Once
	sharedContextErr  error
)

// initSharedContext initializes the shared audio context once
func initSharedContext() (*oto.Context, error) {
	sharedContextOnce.Do(func() {
		op := &oto.NewContextOptions{
			SampleRate:   SampleRate,
			ChannelCount: ChannelCount,
			Format:       oto.FormatSignedInt16LE,
		}

		ctx, ready, err := oto.NewContext(op)
		if err != nil {
			sharedContextErr = fmt.Errorf("failed to create audio context: %w", err)
			return
		}
		<-ready
		sharedContext = ctx
	})
	return sharedContext, sharedContextErr
}

// Player handles audio output
type Player struct {
	context       *oto.Context
	volume        float64
	currentPlayer *oto.Player
	stopped       bool
	mu            sync.Mutex
}

// NewPlayer creates a new audio player
func NewPlayer() (*Player, error) {
	ctx, err := initSharedContext()
	if err != nil {
		return nil, err
	}

	return &Player{
		context: ctx,
		volume:  0.7,
	}, nil
}

// SetVolume sets the playback volume (0.0 to 1.0)
func (p *Player) SetVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	p.volume = v
}

// PlaySamples plays a slice of float64 samples (-1.0 to 1.0)
func (p *Player) PlaySamples(samples []float64) error {
	p.mu.Lock()
	p.stopped = false
	p.mu.Unlock()

	// Convert float64 samples to int16 bytes
	buf := make([]byte, len(samples)*BitDepth)
	for i, s := range samples {
		// Apply volume
		s *= p.volume

		// Clamp
		if s > 1.0 {
			s = 1.0
		}
		if s < -1.0 {
			s = -1.0
		}

		// Convert to int16
		val := int16(s * 32767)
		buf[i*2] = byte(val)
		buf[i*2+1] = byte(val >> 8)
	}

	player := p.context.NewPlayer(&bytesReader{data: buf})

	p.mu.Lock()
	p.currentPlayer = player
	p.mu.Unlock()

	player.Play()

	// Wait for playback to complete or stop signal
	for player.IsPlaying() {
		p.mu.Lock()
		stopped := p.stopped
		p.mu.Unlock()
		if stopped {
			player.Pause()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	p.mu.Lock()
	p.currentPlayer = nil
	p.mu.Unlock()

	return player.Close()
}

// Stop stops any currently playing audio
func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopped = true
	if p.currentPlayer != nil {
		p.currentPlayer.Pause()
	}
}

// PlayStream plays audio from a sample generator function
// The generator receives the sample index and returns a sample value
func (p *Player) PlayStream(duration time.Duration, generator func(sampleIndex int) float64) error {
	totalSamples := int(float64(SampleRate) * duration.Seconds())
	samples := make([]float64, totalSamples)

	for i := 0; i < totalSamples; i++ {
		samples[i] = generator(i)
	}

	return p.PlaySamples(samples)
}

// Close releases audio resources
func (p *Player) Close() error {
	// oto context doesn't need explicit close
	return nil
}

// bytesReader wraps a byte slice to implement io.Reader
type bytesReader struct {
	data []byte
	pos  int
}

func (r *bytesReader) Read(p []byte) (n int, err error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n = copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}
