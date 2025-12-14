// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package stats

import (
	"fmt"
	"sync"
	"time"
)

// Collector tracks connection statistics and provides callbacks for UI updates
type Collector struct {
	mu            sync.RWMutex
	bytesSent     int64
	bytesReceived int64
	sessionStart  time.Time

	// Callbacks
	logCallback      func(string)
	activityCallback func(tx, rx bool)
	statsCallback    func(sent, recv int64, duration time.Duration)

	stopCh chan struct{}
	wg     sync.WaitGroup
}

// NewCollector creates a new stats collector
func NewCollector() *Collector {
	return &Collector{
		sessionStart: time.Now(),
		stopCh:       make(chan struct{}),
	}
}

// SetLogCallback sets the callback for log messages
func (c *Collector) SetLogCallback(callback func(string)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logCallback = callback
}

// SetActivityCallback sets the callback for TX/RX activity indicators
func (c *Collector) SetActivityCallback(callback func(tx, rx bool)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.activityCallback = callback
}

// SetStatsCallback sets the callback for stats bar updates
func (c *Collector) SetStatsCallback(callback func(sent, recv int64, duration time.Duration)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.statsCallback = callback
}

// Start begins periodic UI updates (every second)
func (c *Collector) Start() {
	c.mu.Lock()
	c.sessionStart = time.Now()
	c.bytesSent = 0
	c.bytesReceived = 0
	c.stopCh = make(chan struct{})
	c.mu.Unlock()

	c.wg.Add(1)
	go c.periodicUIUpdate()
}

// Stop ends stats collection and logs final summary
func (c *Collector) Stop() {
	c.mu.Lock()
	if c.stopCh != nil {
		close(c.stopCh)
	}
	c.mu.Unlock()

	c.wg.Wait()
	c.logFinalStats()
}

// AddBytesSent records bytes sent and triggers TX activity
func (c *Collector) AddBytesSent(n int) {
	c.mu.Lock()
	c.bytesSent += int64(n)
	activityCb := c.activityCallback
	statsCb := c.statsCallback
	sent := c.bytesSent
	recv := c.bytesReceived
	duration := time.Since(c.sessionStart)
	c.mu.Unlock()

	// Trigger TX activity indicator
	if activityCb != nil {
		activityCb(true, false)
	}

	// Update stats display
	if statsCb != nil {
		statsCb(sent, recv, duration)
	}
}

// AddBytesReceived records bytes received and triggers RX activity
func (c *Collector) AddBytesReceived(n int) {
	c.mu.Lock()
	c.bytesReceived += int64(n)
	activityCb := c.activityCallback
	statsCb := c.statsCallback
	sent := c.bytesSent
	recv := c.bytesReceived
	duration := time.Since(c.sessionStart)
	c.mu.Unlock()

	// Trigger RX activity indicator
	if activityCb != nil {
		activityCb(false, true)
	}

	// Update stats display
	if statsCb != nil {
		statsCb(sent, recv, duration)
	}
}

// GetStats returns current statistics
func (c *Collector) GetStats() (sent, recv int64, duration time.Duration) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.bytesSent, c.bytesReceived, time.Since(c.sessionStart)
}

func (c *Collector) periodicUIUpdate() {
	defer c.wg.Done()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.updateStatsUI()
		case <-c.stopCh:
			return
		}
	}
}

func (c *Collector) updateStatsUI() {
	c.mu.RLock()
	sent := c.bytesSent
	recv := c.bytesReceived
	duration := time.Since(c.sessionStart)
	statsCb := c.statsCallback
	c.mu.RUnlock()

	if statsCb != nil {
		statsCb(sent, recv, duration)
	}
}

func (c *Collector) logFinalStats() {
	c.mu.RLock()
	sent := c.bytesSent
	recv := c.bytesReceived
	elapsed := time.Since(c.sessionStart)
	logCb := c.logCallback
	c.mu.RUnlock()

	if logCb == nil {
		return
	}

	msg := fmt.Sprintf("Session: ↑ %s  ↓ %s  |  Duration: %s",
		FormatBytes(sent),
		FormatBytes(recv),
		FormatDuration(elapsed))

	logCb(msg)
}

// FormatBytes formats bytes into human-readable string (KB, MB, etc.)
func FormatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

// FormatDuration formats duration as HH:MM:SS
func FormatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	d -= m * time.Minute
	s := d / time.Second
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}
