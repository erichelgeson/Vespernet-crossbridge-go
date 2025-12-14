// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package logger

import (
	"sync"
	"time"
)

// Status represents connection status
type Status int

const (
	StatusDisconnected Status = iota
	StatusConnecting
	StatusConnected
)

// UILogger is a callback function for sending messages to the UI
type UILogger func(message string)

// StatusCallback is a callback function for status changes
type StatusCallback func(status Status)

// ActivityCallback is a callback for TX/RX activity indicators
type ActivityCallback func(tx, rx bool)

// StatsCallback is a callback for stats bar updates
type StatsCallback func(sent, recv int64, duration time.Duration)

var (
	uiLogger         UILogger
	statusCallback   StatusCallback
	activityCallback ActivityCallback
	statsCallback    StatsCallback
	mu               sync.RWMutex
)

// SetUILogger sets the callback function for UI logging
func SetUILogger(logger UILogger) {
	mu.Lock()
	defer mu.Unlock()
	uiLogger = logger
}

// SetStatusCallback sets the callback function for status changes
func SetStatusCallback(callback StatusCallback) {
	mu.Lock()
	defer mu.Unlock()
	statusCallback = callback
}

// LogToUI sends a user-friendly message to the UI
func LogToUI(message string) {
	mu.RLock()
	defer mu.RUnlock()
	if uiLogger != nil {
		uiLogger(message)
	}
}

// SetStatus updates the connection status
func SetStatus(status Status) {
	mu.RLock()
	defer mu.RUnlock()
	if statusCallback != nil {
		statusCallback(status)
	}
}

// SetActivityCallback sets the callback for TX/RX activity indicators
func SetActivityCallback(callback ActivityCallback) {
	mu.Lock()
	defer mu.Unlock()
	activityCallback = callback
}

// SetStatsCallback sets the callback for stats bar updates
func SetStatsCallback(callback StatsCallback) {
	mu.Lock()
	defer mu.Unlock()
	statsCallback = callback
}

// TriggerActivity notifies the UI of TX/RX activity
func TriggerActivity(tx, rx bool) {
	mu.RLock()
	defer mu.RUnlock()
	if activityCallback != nil {
		activityCallback(tx, rx)
	}
}

// UpdateStats updates the stats bar display
func UpdateStats(sent, recv int64, duration time.Duration) {
	mu.RLock()
	defer mu.RUnlock()
	if statsCallback != nil {
		statsCallback(sent, recv, duration)
	}
}
