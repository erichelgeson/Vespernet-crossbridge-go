// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package modem

import (
	"sync"
)

// SocketConn is an interface for socket connections to avoid import cycles
type SocketConn interface {
	Read(size int) ([]byte, error)
	Write(data []byte) (int, error)
	Close() error
	IsConnected() bool
}

// Config holds modem configuration
type Config struct {
	Username     string
	Password     string
	Debug        bool
	ConnectSpeed int
	BaudRate     int
	PlaySounds   bool    // Play modem sounds during dialing
	SoundVolume  float64 // Volume for modem sounds (0.0 to 1.0)
}

// ConnectionState tracks the modem's connection state
type ConnectionState struct {
	Connected     bool
	InCommandMode bool
	SocketConn    SocketConn
	mu            sync.RWMutex
}

// NewConnectionState creates a new connection state
func NewConnectionState() *ConnectionState {
	return &ConnectionState{
		Connected:     false,
		InCommandMode: true,
		SocketConn:    nil,
	}
}

// SetConnected sets the connection state
func (cs *ConnectionState) SetConnected(connected bool) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.Connected = connected
}

// SetCommandMode sets command mode state
func (cs *ConnectionState) SetCommandMode(inCommand bool) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.InCommandMode = inCommand
}

// SetSocketConn sets the socket connection
func (cs *ConnectionState) SetSocketConn(conn SocketConn) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.SocketConn = conn
}

// GetState returns the current state
func (cs *ConnectionState) GetState() (connected, inCommandMode bool, socketConn SocketConn) {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.Connected, cs.InCommandMode, cs.SocketConn
}

// IsConnected returns connection status
func (cs *ConnectionState) IsConnected() bool {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.Connected
}

// IsInCommandMode returns command mode status
func (cs *ConnectionState) IsInCommandMode() bool {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.InCommandMode
}

// GetSocketConn returns the socket connection
func (cs *ConnectionState) GetSocketConn() SocketConn {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.SocketConn
}

// ConnectionQuality holds connection quality metrics
type ConnectionQuality struct {
	SignalStrength int
	LineQuality    int
	ErrorRate      float64
	Throughput     int
	ConnectionType string
}

// NewConnectionQuality creates default connection quality
func NewConnectionQuality(connectSpeed int, connectionType string) *ConnectionQuality {
	return &ConnectionQuality{
		SignalStrength: 85 + randomInt(16),  // 85-100
		LineQuality:    90 + randomInt(11),  // 90-100
		ErrorRate:      0.0001 + randomFloat()*0.0019,
		Throughput:     connectSpeed,
		ConnectionType: connectionType,
	}
}
