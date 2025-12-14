// VesperNet PPP Bridge - Tone Generators
// Copyright (C) 2025 Christian "fogWraith" Bergman
// GNU General Public License v3

package audio

import (
	"math"
	"math/rand"
)

// DTMF frequency pairs for each digit
var dtmfFreqs = map[rune][2]float64{
	'1': {697, 1209}, '2': {697, 1336}, '3': {697, 1477}, 'A': {697, 1633},
	'4': {770, 1209}, '5': {770, 1336}, '6': {770, 1477}, 'B': {770, 1633},
	'7': {852, 1209}, '8': {852, 1336}, '9': {852, 1477}, 'C': {852, 1633},
	'*': {941, 1209}, '0': {941, 1336}, '#': {941, 1477}, 'D': {941, 1633},
}

// SineWave generates a sine wave sample at the given frequency
func SineWave(t, freq float64) float64 {
	return math.Sin(2 * math.Pi * freq * t)
}

// DualTone generates a combined dual-tone signal
func DualTone(t, freq1, freq2 float64) float64 {
	return 0.5 * (SineWave(t, freq1) + SineWave(t, freq2))
}

// DialTone generates US dial tone (350 Hz + 440 Hz)
func DialTone(t float64) float64 {
	return DualTone(t, 350, 440)
}

// RingbackTone generates US ringback tone (440 Hz + 480 Hz)
func RingbackTone(t float64) float64 {
	return DualTone(t, 440, 480)
}

// BusyTone generates US busy signal (480 Hz + 620 Hz)
func BusyTone(t float64) float64 {
	return DualTone(t, 480, 620)
}

// AnswerTone generates the 2100 Hz answer tone (used by V.25)
func AnswerTone(t float64) float64 {
	return SineWave(t, 2100)
}

// AnswerToneWithPhaseReversal generates 2100 Hz with periodic phase reversals (V.8)
func AnswerToneWithPhaseReversal(t float64) float64 {
	// Phase reversal every 450ms
	period := 0.450
	phase := math.Floor(t/period) * math.Pi
	return math.Sin(2*math.Pi*2100*t + phase)
}

// DTMFDigit generates a DTMF tone for the given digit
func DTMFDigit(t float64, digit rune) float64 {
	freqs, ok := dtmfFreqs[digit]
	if !ok {
		return 0
	}
	return DualTone(t, freqs[0], freqs[1])
}

// FSK generates Frequency Shift Keying signal (used in V.21, V.23)
func FSK(t, markFreq, spaceFreq float64, bit bool) float64 {
	if bit {
		return SineWave(t, markFreq)
	}
	return SineWave(t, spaceFreq)
}

// WhiteNoise generates random noise
func WhiteNoise() float64 {
	return rand.Float64()*2 - 1
}

// PinkNoise generates pink noise (1/f noise) - approximation
func PinkNoise(state *[3]float64) float64 {
	white := WhiteNoise()
	state[0] = 0.99886*state[0] + white*0.0555179
	state[1] = 0.99332*state[1] + white*0.0750759
	state[2] = 0.96900*state[2] + white*0.1538520
	return (state[0] + state[1] + state[2] + white*0.5362) * 0.25
}

// Envelope applies an ADSR-like envelope
func Envelope(t, duration, attack, decay, sustain, release float64) float64 {
	releaseStart := duration - release
	if t < attack {
		return t / attack
	}
	if t < attack+decay {
		return 1.0 - (1.0-sustain)*((t-attack)/decay)
	}
	if t < releaseStart {
		return sustain
	}
	if t < duration {
		return sustain * (1 - (t-releaseStart)/release)
	}
	return 0
}

// FadeIn applies a fade-in effect
func FadeIn(sample float64, t, duration float64) float64 {
	if t >= duration {
		return sample
	}
	return sample * (t / duration)
}

// FadeOut applies a fade-out effect
func FadeOut(sample float64, t, totalDuration, fadeDuration float64) float64 {
	fadeStart := totalDuration - fadeDuration
	if t < fadeStart {
		return sample
	}
	return sample * (1 - (t-fadeStart)/fadeDuration)
}

// FrequencySweep generates a frequency sweep (chirp)
func FrequencySweep(t, startFreq, endFreq, duration float64) float64 {
	// Linear sweep
	freq := startFreq + (endFreq-startFreq)*(t/duration)
	return SineWave(t, freq)
}

// AmplitudeModulation applies AM to a carrier signal
func AmplitudeModulation(carrier, modFreq, modDepth, t float64) float64 {
	modulator := 1.0 + modDepth*SineWave(t, modFreq)
	return carrier * modulator
}

// FrequencyModulation applies FM to a signal
func FrequencyModulation(t, carrierFreq, modFreq, modIndex float64) float64 {
	return math.Sin(2*math.Pi*carrierFreq*t + modIndex*math.Sin(2*math.Pi*modFreq*t))
}

// Mix combines multiple samples with equal weighting
func Mix(samples ...float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	sum := 0.0
	for _, s := range samples {
		sum += s
	}
	return sum / float64(len(samples))
}

// MixWeighted combines samples with specified weights
func MixWeighted(samples []float64, weights []float64) float64 {
	if len(samples) == 0 || len(samples) != len(weights) {
		return 0
	}
	sum := 0.0
	totalWeight := 0.0
	for i, s := range samples {
		sum += s * weights[i]
		totalWeight += weights[i]
	}
	if totalWeight == 0 {
		return 0
	}
	return sum / totalWeight
}

// SampleTime converts a sample index to time in seconds
func SampleTime(sampleIndex int) float64 {
	return float64(sampleIndex) / float64(SampleRate)
}

// DurationSamples returns the number of samples for a given duration
func DurationSamples(seconds float64) int {
	return int(seconds * float64(SampleRate))
}
