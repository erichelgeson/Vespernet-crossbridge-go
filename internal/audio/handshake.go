// VesperNet PPP Bridge - Modem Handshake Sound Sequences
// Copyright (C) 2025 Christian "fogWraith" Bergman
// GNU General Public License v3

package audio

import (
	"bytes"
	"embed"
	"encoding/binary"
	"fmt"
	"io"
)

// ModemProfile represents a modem sound profile
type ModemProfile string

const (
	ProfileV21    ModemProfile = "V.21"    // 300 baud
	ProfileV22bis ModemProfile = "V.22bis" // 2400 bps
	ProfileV32bis ModemProfile = "V.32bis" // 14400 bps
	ProfileV34    ModemProfile = "V.34"    // 33600 bps
	ProfileV90    ModemProfile = "V.90"    // 56k
	ProfileV92    ModemProfile = "V.92"    // 56k with MOH
)

// HandshakeConfig configures the handshake sound generation
type HandshakeConfig struct {
	Profile         ModemProfile
	PhoneNumber     string  // For DTMF dialing
	IncludeDialTone bool    // Play dial tone before dialing
	IncludeRinging  bool    // Play ringback tone
	ConnectionSpeed int     // Reported connection speed
	NoiseLevel      float64 // Line noise level (0.0 to 1.0)
}

// DefaultHandshakeConfig returns a default handshake configuration
func DefaultHandshakeConfig() *HandshakeConfig {
	return &HandshakeConfig{
		Profile:         ProfileV34,
		PhoneNumber:     "5551234",
		IncludeDialTone: true,
		IncludeRinging:  true,
		ConnectionSpeed: 33600,
		NoiseLevel:      0.02,
	}
}

//go:embed sounds/*.wav
var soundFiles embed.FS

// handshakeWavFiles maps modem profiles to their WAV file names
var handshakeWavFiles = map[ModemProfile]string{
	ProfileV21:    "sounds/v21.wav",
	ProfileV22bis: "sounds/v22b.wav",
	ProfileV32bis: "sounds/v32b.wav",
	ProfileV34:    "sounds/v34.wav",
	ProfileV90:    "sounds/v90.wav",
	ProfileV92:    "sounds/v92.wav",
}

// GenerateHandshake generates a complete modem handshake sound sequence
// Uses synthesized dial tone, DTMF, and ringback, followed by embedded WAV
func GenerateHandshake(cfg *HandshakeConfig) []float64 {
	var samples []float64

	// Synthesized intro sequence (these sound authentic when synthesized)
	if cfg.IncludeDialTone {
		samples = append(samples, generateDialToneSequence(0.8)...)
	}

	samples = append(samples, generateDTMFSequence(cfg.PhoneNumber)...)

	if cfg.IncludeRinging {
		samples = append(samples, generateRingbackSequence(1)...)
	}

	// Load the actual modem handshake from embedded WAV file
	handshakeSamples, err := loadHandshakeWav(cfg.Profile)
	if err != nil {
		// Fallback: generate a simple placeholder tone
		fmt.Printf("Warning: Could not load handshake WAV for %s: %v\n", cfg.Profile, err)
		handshakeSamples = generatePlaceholderHandshake(3.0)
	}

	samples = append(samples, handshakeSamples...)

	// Connect tone at the end
	samples = append(samples, generateConnectTone()...)

	return samples
}

// loadHandshakeWav loads a modem handshake WAV file and returns samples normalized to -1.0 to 1.0
func loadHandshakeWav(profile ModemProfile) ([]float64, error) {
	filename, ok := handshakeWavFiles[profile]
	if !ok {
		return nil, fmt.Errorf("no WAV file for profile %s", profile)
	}

	data, err := soundFiles.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read embedded WAV: %w", err)
	}

	return decodeWav(data)
}

// decodeWav decodes a WAV file and returns normalized float64 samples
// Supports 8-bit unsigned, 16-bit signed, and 32-bit signed PCM
func decodeWav(data []byte) ([]float64, error) {
	r := bytes.NewReader(data)

	// Read RIFF header
	var riffHeader [4]byte
	if _, err := io.ReadFull(r, riffHeader[:]); err != nil {
		return nil, fmt.Errorf("failed to read RIFF header: %w", err)
	}
	if string(riffHeader[:]) != "RIFF" {
		return nil, fmt.Errorf("not a RIFF file")
	}

	// Skip file size
	var fileSize uint32
	binary.Read(r, binary.LittleEndian, &fileSize)

	// Read WAVE format
	var waveHeader [4]byte
	if _, err := io.ReadFull(r, waveHeader[:]); err != nil {
		return nil, fmt.Errorf("failed to read WAVE header: %w", err)
	}
	if string(waveHeader[:]) != "WAVE" {
		return nil, fmt.Errorf("not a WAVE file")
	}

	// Find fmt chunk
	var audioFormat, numChannels uint16
	var fileSampleRate, byteRate uint32
	var blockAlign, bitsPerSample uint16

	for {
		var chunkID [4]byte
		var chunkSize uint32
		if _, err := io.ReadFull(r, chunkID[:]); err != nil {
			return nil, fmt.Errorf("failed to find fmt chunk: %w", err)
		}
		binary.Read(r, binary.LittleEndian, &chunkSize)

		if string(chunkID[:]) == "fmt " {
			binary.Read(r, binary.LittleEndian, &audioFormat)
			binary.Read(r, binary.LittleEndian, &numChannels)
			binary.Read(r, binary.LittleEndian, &fileSampleRate)
			binary.Read(r, binary.LittleEndian, &byteRate)
			binary.Read(r, binary.LittleEndian, &blockAlign)
			binary.Read(r, binary.LittleEndian, &bitsPerSample)

			// Skip any extra fmt bytes
			if chunkSize > 16 {
				r.Seek(int64(chunkSize-16), io.SeekCurrent)
			}
			break
		} else {
			// Skip this chunk
			r.Seek(int64(chunkSize), io.SeekCurrent)
		}
	}

	if audioFormat != 1 {
		return nil, fmt.Errorf("unsupported audio format %d (only PCM supported)", audioFormat)
	}

	_ = byteRate   // unused but read for completeness
	_ = blockAlign // unused but read for completeness

	// Find data chunk
	var dataSize uint32
	for {
		var chunkID [4]byte
		if _, err := io.ReadFull(r, chunkID[:]); err != nil {
			return nil, fmt.Errorf("failed to find data chunk: %w", err)
		}
		binary.Read(r, binary.LittleEndian, &dataSize)

		if string(chunkID[:]) == "data" {
			break
		} else {
			r.Seek(int64(dataSize), io.SeekCurrent)
		}
	}

	// Read samples
	bytesPerSample := int(bitsPerSample / 8)
	numSamples := int(dataSize) / bytesPerSample / int(numChannels)
	samples := make([]float64, numSamples)

	for i := 0; i < numSamples; i++ {
		var sampleSum float64

		for ch := 0; ch < int(numChannels); ch++ {
			var sample float64

			switch bitsPerSample {
			case 8:
				var s uint8
				binary.Read(r, binary.LittleEndian, &s)
				sample = (float64(s) - 128) / 128.0
			case 16:
				var s int16
				binary.Read(r, binary.LittleEndian, &s)
				sample = float64(s) / 32768.0
			case 32:
				var s int32
				binary.Read(r, binary.LittleEndian, &s)
				sample = float64(s) / 2147483648.0
			default:
				return nil, fmt.Errorf("unsupported bit depth: %d", bitsPerSample)
			}

			sampleSum += sample
		}

		// Mix channels to mono
		samples[i] = sampleSum / float64(numChannels)
	}

	// Resample if necessary to match our target sample rate
	if int(fileSampleRate) != SampleRate {
		samples = resample(samples, int(fileSampleRate), SampleRate)
	}

	return samples, nil
}

// resample converts samples from one sample rate to another using linear interpolation
func resample(samples []float64, fromRate, toRate int) []float64 {
	if fromRate == toRate {
		return samples
	}

	ratio := float64(fromRate) / float64(toRate)
	newLen := int(float64(len(samples)) / ratio)
	result := make([]float64, newLen)

	for i := 0; i < newLen; i++ {
		srcPos := float64(i) * ratio
		srcIdx := int(srcPos)
		frac := srcPos - float64(srcIdx)

		if srcIdx+1 < len(samples) {
			result[i] = samples[srcIdx]*(1-frac) + samples[srcIdx+1]*frac
		} else if srcIdx < len(samples) {
			result[i] = samples[srcIdx]
		}
	}

	return result
}

// generatePlaceholderHandshake generates a simple tone as fallback
func generatePlaceholderHandshake(duration float64) []float64 {
	numSamples := DurationSamples(duration)
	samples := make([]float64, numSamples)

	for i := 0; i < numSamples; i++ {
		t := SampleTime(i)
		// Simple 1800 Hz tone with some modulation
		sample := SineWave(t, 1800) * 0.4
		sample *= Envelope(t, duration, 0.1, 0.2, 0.7, 0.2)
		samples[i] = sample
	}

	return samples
}

// generateDialToneSequence generates a dial tone sequence
func generateDialToneSequence(duration float64) []float64 {
	numSamples := DurationSamples(duration)
	samples := make([]float64, numSamples)

	for i := 0; i < numSamples; i++ {
		t := SampleTime(i)
		samples[i] = DialTone(t) * 0.6
		if t > duration-0.05 {
			samples[i] *= (duration - t) / 0.05
		}
	}
	return samples
}

// generateDTMFSequence generates DTMF tones for a phone number
func generateDTMFSequence(number string) []float64 {
	toneDuration := 0.1
	pauseDuration := 0.05
	var samples []float64

	for _, digit := range number {
		numSamples := DurationSamples(toneDuration)
		for i := 0; i < numSamples; i++ {
			t := SampleTime(i)
			sample := DTMFDigit(t, digit) * 0.7
			if t < 0.005 {
				sample *= t / 0.005
			}
			if t > toneDuration-0.005 {
				sample *= (toneDuration - t) / 0.005
			}
			samples = append(samples, sample)
		}
		pauseSamples := DurationSamples(pauseDuration)
		for i := 0; i < pauseSamples; i++ {
			samples = append(samples, 0)
		}
	}
	return samples
}

// generateRingbackSequence generates ringback tones
func generateRingbackSequence(rings int) []float64 {
	onDuration := 2.0
	offDuration := 4.0
	var samples []float64

	for r := 0; r < rings; r++ {
		numSamples := DurationSamples(onDuration)
		for i := 0; i < numSamples; i++ {
			t := SampleTime(i)
			sample := RingbackTone(t) * 0.5
			if t < 0.02 {
				sample *= t / 0.02
			}
			if t > onDuration-0.02 {
				sample *= (onDuration - t) / 0.02
			}
			samples = append(samples, sample)
		}
		if r < rings-1 {
			silenceSamples := DurationSamples(offDuration)
			for i := 0; i < silenceSamples; i++ {
				samples = append(samples, 0)
			}
		}
	}
	pauseSamples := DurationSamples(0.5)
	for i := 0; i < pauseSamples; i++ {
		samples = append(samples, 0)
	}
	return samples
}

// generateConnectTone generates the final "connected" confirmation tone
func generateConnectTone() []float64 {
	duration := 0.3
	numSamples := DurationSamples(duration)
	samples := make([]float64, numSamples)

	for i := 0; i < numSamples; i++ {
		t := SampleTime(i)
		sample := 0.4 * SineWave(t, 1000)
		sample += 0.3 * SineWave(t, 1400)
		env := Envelope(t, duration, 0.01, 0.05, 0.6, 0.1)
		samples[i] = sample * env
	}
	return samples
}
