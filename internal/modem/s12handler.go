// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package modem

import (
	"bytes"
	"time"
)

// S12Handler handles Hayes +++ escape sequence detection
type S12Handler struct {
	commandProcessor *CommandProcessor
	lastDataTime     *time.Time
	armed            bool
	pending          bool
	pendingSince     *time.Time
	pendingBuffer    []byte
}

// NewS12Handler creates a new S12 escape sequence handler
func NewS12Handler(cp *CommandProcessor) *S12Handler {
	return &S12Handler{
		commandProcessor: cp,
		pendingBuffer:    make([]byte, 0),
	}
}

// guardTimeSeconds returns the guard time from S12 register
func (h *S12Handler) guardTimeSeconds() float64 {
	return h.commandProcessor.GetEscapeGuardTime()
}

// HandleData processes incoming data for escape sequence detection
// Returns (processedData, escapeTriggered)
func (h *S12Handler) HandleData(chunk []byte, now time.Time) ([]byte, bool) {
	guardTime := h.guardTimeSeconds()
	h.lastDataTime = &now

	// If guard time is 0, we're always armed
	if guardTime == 0 {
		h.armed = true
	}

	// If we're pending (saw +++ and waiting for guard time)
	if h.pending {
		// If guard time is 0 or not enough time has passed, cancel pending
		if guardTime == 0 || (h.pendingSince != nil && now.Sub(*h.pendingSince).Seconds() < guardTime) {
			restored := h.cancelPendingBuffer()
			restored = append(restored, chunk...)
			h.armed = false
			return restored, false
		}
	}

	// Check for +++ escape sequence
	if h.armed && bytes.Equal(chunk, []byte("+++")) {
		if guardTime == 0 {
			// Immediate escape
			h.armed = false
			return nil, true
		}
		// Start pending period
		h.pending = true
		h.pendingSince = &now
		h.pendingBuffer = []byte("+++")
		h.armed = false
		return nil, false
	}

	h.armed = false
	return chunk, false
}

// HandleIdle checks for escape sequence completion during idle time
// Returns true if escape sequence was triggered
func (h *S12Handler) HandleIdle(now time.Time) bool {
	guardTime := h.guardTimeSeconds()

	if h.pending {
		// Check if guard time has passed
		if guardTime == 0 || (h.pendingSince != nil && now.Sub(*h.pendingSince).Seconds() >= guardTime) {
			h.cancelPendingBuffer()
			return true
		}
		return false
	}

	// If guard time is 0, always arm
	if guardTime == 0 {
		h.armed = true
		return false
	}

	// Check if enough idle time has passed to arm
	if h.lastDataTime != nil && now.Sub(*h.lastDataTime).Seconds() >= guardTime {
		h.armed = true
	}

	return false
}

// cancelPendingBuffer clears the pending buffer and returns its contents
func (h *S12Handler) cancelPendingBuffer() []byte {
	data := h.pendingBuffer
	h.pendingBuffer = make([]byte, 0)
	h.pending = false
	h.pendingSince = nil
	return data
}

// Reset resets the handler state
func (h *S12Handler) Reset() {
	h.lastDataTime = nil
	h.armed = false
	h.pending = false
	h.pendingSince = nil
	h.pendingBuffer = make([]byte, 0)
}
