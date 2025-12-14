// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package serial

import (
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial"
)

// PhysicalConnection wraps a physical serial port
type PhysicalConnection struct {
	device       string
	baudRate     int
	readTimeout  time.Duration
	writeTimeout time.Duration
	port         serial.Port
	logger       *log.Logger
	mu           sync.Mutex
	closed       bool
}

// NewPhysicalConnection creates a new physical serial connection
func NewPhysicalConnection(device string, baudRate int, readTimeout, writeTimeout time.Duration) (*PhysicalConnection, error) {
	p := &PhysicalConnection{
		device:       device,
		baudRate:     baudRate,
		readTimeout:  readTimeout,
		writeTimeout: writeTimeout,
		logger:       log.New(os.Stderr, "[serial] ", log.LstdFlags),
	}

	if err := p.connect(); err != nil {
		return nil, err
	}

	return p, nil
}

func (p *PhysicalConnection) connect() error {
	mode := &serial.Mode{
		BaudRate: p.baudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	}

	port, err := serial.Open(p.device, mode)
	if err != nil {
		return fmt.Errorf("failed to open serial port %s: %w", p.device, err)
	}

	// Set read timeout
	if err := port.SetReadTimeout(p.readTimeout); err != nil {
		port.Close()
		return fmt.Errorf("failed to set read timeout: %w", err)
	}

	p.port = port
	p.logger.Printf("Physical serial connection opened: %s at %d baud", p.device, p.baudRate)

	return nil
}

// Read reads data from the serial port
func (p *PhysicalConnection) Read(size int) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.port == nil || p.closed {
		return nil, nil
	}

	buf := make([]byte, size)
	n, err := p.port.Read(buf)
	if err != nil {
		// Check for disconnect conditions
		if strings.Contains(err.Error(), "device reports readiness") ||
			strings.Contains(err.Error(), "No such file or directory") {
			p.logger.Printf("Physical serial device disconnected: %v", err)
			p.closeInternal()
			return nil, nil
		}
		return nil, err
	}

	if n == 0 {
		return nil, nil
	}

	return buf[:n], nil
}

// Write writes data to the serial port
func (p *PhysicalConnection) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.port == nil || p.closed {
		return 0, nil
	}

	n, err := p.port.Write(data)
	if err != nil {
		p.logger.Printf("Serial write error: %v", err)
		return 0, err
	}

	return n, nil
}

// Flush flushes the serial port buffers
func (p *PhysicalConnection) Flush() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.port == nil || p.closed {
		return nil
	}

	return p.port.Drain()
}

// Close closes the serial port
func (p *PhysicalConnection) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.closeInternal()
}

func (p *PhysicalConnection) closeInternal() error {
	if p.port != nil && !p.closed {
		err := p.port.Close()
		p.closed = true
		p.port = nil
		p.logger.Printf("Physical serial connection closed")
		return err
	}
	return nil
}

// IsConnected returns true if the connection is open
func (p *PhysicalConnection) IsConnected() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.port == nil || p.closed {
		return false
	}

	// Check if PTY device file still exists (Linux/macOS)
	if strings.HasPrefix(p.device, "/dev/tty") || strings.HasPrefix(p.device, "/dev/pts") {
		if _, err := os.Stat(p.device); os.IsNotExist(err) {
			p.logger.Printf("PTY device file no longer exists: %s", p.device)
			p.closeInternal()
			return false
		}
	}

	return true
}

// GetAvailablePorts returns a list of available serial ports including PTY devices
func GetAvailablePorts() ([]string, error) {
	var ports []string

	// Get traditional serial ports
	serialPorts, err := serial.GetPortsList()
	if err == nil {
		ports = append(ports, serialPorts...)
	}

	// On Linux, also list PTY devices from /dev/pts/
	ptsDir := "/dev/pts"
	if entries, err := os.ReadDir(ptsDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() && entry.Name() != "ptmx" {
				ports = append(ports, ptsDir+"/"+entry.Name())
			}
		}
	}

	return ports, nil
}
