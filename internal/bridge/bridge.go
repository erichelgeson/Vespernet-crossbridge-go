// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package bridge

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fogWraith/crossbridge-go/internal/config"
	"github.com/fogWraith/crossbridge-go/internal/logger"
	"github.com/fogWraith/crossbridge-go/internal/modem"
	"github.com/fogWraith/crossbridge-go/internal/serial"
	"github.com/fogWraith/crossbridge-go/internal/stats"
)

// PPPBridge orchestrates the serial-to-socket bridge
type PPPBridge struct {
	config          *config.BridgeConfig
	logger          *log.Logger
	running         bool
	stopCh          chan struct{}
	serialTransport *serial.Transport
	stats           *stats.Collector
	emulator        *modem.Emulator
	mu              sync.RWMutex
}

// NewPPPBridge creates a new PPP bridge
func NewPPPBridge(cfg *config.BridgeConfig) *PPPBridge {
	return &PPPBridge{
		config: cfg,
		logger: log.New(os.Stderr, "[bridge] ", log.LstdFlags),
		stopCh: make(chan struct{}),
	}
}

// RunModemEmulation runs the bridge in modem emulation mode
func (b *PPPBridge) RunModemEmulation() error {
	b.mu.Lock()
	b.running = true
	b.stopCh = make(chan struct{})
	b.mu.Unlock()

	defer func() {
		b.mu.Lock()
		b.running = false
		b.mu.Unlock()
	}()

	b.logger.Printf("Starting modem emulation")
	logger.LogToUI(fmt.Sprintf("Opening serial port %s...", b.config.Config.Device))

	// Create serial transport
	readTimeout := time.Duration(b.config.ReadTimeout * float64(time.Second))
	writeTimeout := time.Duration(b.config.WriteTimeout * float64(time.Second))

	b.mu.Lock()
	b.serialTransport = serial.NewTransport(b.config.BufferSize, readTimeout, writeTimeout)
	b.mu.Unlock()

	if err := b.serialTransport.Connect(b.config.Config.Device, b.config.Config.BaudRate); err != nil {
		logger.LogToUI(fmt.Sprintf("Failed to open serial port: %v", err))
		return fmt.Errorf("serial connection failed: %w", err)
	}
	defer func() {
		b.serialTransport.Close()
		b.mu.Lock()
		b.serialTransport = nil
		b.mu.Unlock()
	}()

	logger.LogToUI(fmt.Sprintf("Serial port open at %d baud", b.config.Config.BaudRate))
	logger.LogToUI("Modem emulation ready - waiting for AT commands...")

	// Create modem config
	modemConfig := &modem.Config{
		Username:     b.config.Config.Username,
		Password:     b.config.Config.Password,
		Debug:        b.config.Config.Debug,
		ConnectSpeed: b.config.Config.ConnectSpeed,
		BaudRate:     b.config.Config.BaudRate,
		PlaySounds:   b.config.Config.PlaySounds,
		SoundVolume:  b.config.Config.SoundVolume,
	}

	// Create socket factory function
	socketFactory := func(serverHost string, serverPort int) (modem.SocketConn, error) {
		st := NewSocketTransport(b.config)
		if err := st.Connect(serverHost, serverPort); err != nil {
			return nil, err
		}
		return st, nil
	}

	// Create and run modem emulator
	b.emulator = modem.NewEmulator(modemConfig, config.IsWindows(), socketFactory)

	return b.emulator.EmulateModem(
		b.serialTransport,
		b.config.Config.ServerHost,
		b.config.Config.ServerPort,
	)
}

// RunDirectBridge runs the bridge in direct mode (no modem emulation)
func (b *PPPBridge) RunDirectBridge() error {
	b.mu.Lock()
	b.running = true
	b.stopCh = make(chan struct{})
	b.mu.Unlock()

	defer func() {
		b.mu.Lock()
		b.running = false
		b.mu.Unlock()
	}()

	b.logger.Printf("Starting direct bridge")
	logger.SetStatus(logger.StatusConnecting)
	logger.LogToUI(fmt.Sprintf("Opening serial port %s...", b.config.Config.Device))

	// Create serial transport
	readTimeout := time.Duration(b.config.ReadTimeout * float64(time.Second))
	writeTimeout := time.Duration(b.config.WriteTimeout * float64(time.Second))

	b.mu.Lock()
	b.serialTransport = serial.NewTransport(b.config.BufferSize, readTimeout, writeTimeout)
	b.mu.Unlock()

	if err := b.serialTransport.Connect(b.config.Config.Device, b.config.Config.BaudRate); err != nil {
		logger.LogToUI(fmt.Sprintf("Failed to open serial port: %v", err))
		return fmt.Errorf("serial connection failed: %w", err)
	}
	defer func() {
		b.serialTransport.Close()
		b.mu.Lock()
		b.serialTransport = nil
		b.mu.Unlock()
	}()

	logger.LogToUI(fmt.Sprintf("Serial port open at %d baud", b.config.Config.BaudRate))
	logger.LogToUI(fmt.Sprintf("Connecting to server %s:%d...", b.config.Config.ServerHost, b.config.Config.ServerPort))

	// Create socket transport
	socketTransport := NewSocketTransport(b.config)
	if err := socketTransport.Connect(b.config.Config.ServerHost, b.config.Config.ServerPort); err != nil {
		logger.LogToUI(fmt.Sprintf("Connection failed: %v", err))
		return fmt.Errorf("socket connection failed: %w", err)
	}
	defer socketTransport.Close()

	logger.LogToUI("Server connected")
	logger.LogToUI("Authenticating...")

	// Authenticate
	if ok, err := b.authenticateDirect(socketTransport); !ok || err != nil {
		logger.LogToUI("Authentication failed")
		return fmt.Errorf("authentication failed")
	}

	logger.LogToUI("Authentication successful")
	logger.LogToUI("Negotiating connection speed...")

	// Speed negotiation
	if ok, err := b.speedNegotiationDirect(socketTransport); !ok || err != nil {
		logger.LogToUI("Speed negotiation failed")
		return fmt.Errorf("speed negotiation failed")
	}

	b.logger.Printf("Direct bridge ready - starting PPP data bridging")
	logger.LogToUI("PPP session active - bridging data...")
	logger.SetStatus(logger.StatusConnected)

	// Bridge connections
	err := b.bridgeConnections(b.serialTransport, socketTransport)
	logger.SetStatus(logger.StatusDisconnected)
	return err
}

func (b *PPPBridge) authenticateDirect(socketTransport *SocketTransport) (bool, error) {
	authString := fmt.Sprintf("%s:%s\r\n", b.config.Config.Username, b.config.Config.Password)
	b.logger.Printf("Sending authentication")

	if _, err := socketTransport.Write([]byte(authString)); err != nil {
		return false, err
	}

	time.Sleep(500 * time.Millisecond)

	response, err := socketTransport.Read(1024)
	if err != nil {
		b.logger.Printf("Authentication timeout, assuming success")
		return true, nil
	}

	if response != nil && bytes.Contains(response, []byte("Authentication failed")) {
		b.logger.Printf("Authentication failed")
		return false, nil
	}

	b.logger.Printf("Authentication successful")
	return true, nil
}

func (b *PPPBridge) speedNegotiationDirect(socketTransport *SocketTransport) (bool, error) {
	b.logger.Printf("Waiting for speed negotiation...")

	startTime := time.Now()
	timeout := 10 * time.Second

	for time.Since(startTime) < timeout {
		data, err := socketTransport.Read(1024)
		if err != nil {
			continue
		}

		if len(data) > 0 {
			response := string(data)
			b.logger.Printf("Speed negotiation data: %s", response)

			if strings.Contains(response, "NEGOTIATE:") {
				lines := strings.Split(response, "\n")
				for _, line := range lines {
					if strings.Contains(line, "NEGOTIATE:") {
						parts := strings.Split(strings.TrimSpace(line), ":")
						if len(parts) >= 2 {
							speed := strings.TrimSpace(parts[1])
							connType := "Unknown"
							if len(parts) > 2 {
								connType = strings.TrimSpace(parts[2])
							}

							b.logger.Printf("Received speed negotiation: %s bps (%s)", speed, connType)
							b.logger.Printf("Speed negotiation successful for direct bridge: %s bps (%s)", speed, connType)

							return true, nil
						}
					}
				}
			}
		}
	}

	b.logger.Printf("Speed negotiation timeout")
	return false, nil
}

func (b *PPPBridge) bridgeConnections(serialTransport *serial.Transport, socketTransport *SocketTransport) error {
	// Initialize stats collector
	b.stats = stats.NewCollector()
	b.stats.SetLogCallback(logger.LogToUI)
	b.stats.SetActivityCallback(logger.TriggerActivity)
	b.stats.SetStatsCallback(logger.UpdateStats)
	b.stats.Start()
	defer b.stats.Stop()

	serialDone := make(chan error, 1)
	socketDone := make(chan error, 1)

	go func() {
		serialDone <- b.bridgeSerialToSocket(serialTransport, socketTransport)
	}()

	go func() {
		socketDone <- b.bridgeSocketToSerial(socketTransport, serialTransport)
	}()

	// Wait for either bridge to complete
	select {
	case err := <-serialDone:
		b.logger.Printf("Serial to socket bridge ended: %v", err)
	case err := <-socketDone:
		b.logger.Printf("Socket to serial bridge ended: %v", err)
	case <-b.stopCh:
		b.logger.Printf("Bridge stopped by request")
	}

	b.logger.Printf("Bridge connections ended")
	return nil
}

func (b *PPPBridge) bridgeSerialToSocket(serialTransport *serial.Transport, socketTransport *SocketTransport) error {
	dataCount := 0
	noDataCount := 0

	for {
		select {
		case <-b.stopCh:
			return nil
		default:
		}

		data, err := serialTransport.Read()
		if err != nil {
			if strings.Contains(err.Error(), "semaphore timeout") ||
				strings.Contains(err.Error(), "winerror 121") {
				b.logger.Printf("Semaphore timeout detected, applying brief flow control...")
				time.Sleep(10 * time.Millisecond)
				continue
			}
			b.logger.Printf("Serial->Socket error: %v", err)
			return err
		}

		if len(data) > 0 {
			dataCount++
			noDataCount = 0
			if b.stats != nil {
				b.stats.AddBytesSent(len(data))
			}
			if b.config.Config.Debug {
				b.logger.Printf("Serial->Socket #%d: %d bytes", dataCount, len(data))
			}
			if _, err := socketTransport.Write(data); err != nil {
				return err
			}
		} else {
			noDataCount++
			if noDataCount%3000 == 0 {
				b.logger.Printf("No serial data for %.1f seconds", float64(noDataCount)/1000.0)
			}
			time.Sleep(1 * time.Millisecond)
		}
	}
}

func (b *PPPBridge) bridgeSocketToSerial(socketTransport *SocketTransport, serialTransport *serial.Transport) error {
	dataCount := 0
	noDataCount := 0

	for {
		select {
		case <-b.stopCh:
			return nil
		default:
		}

		data, err := socketTransport.Read(0)
		if err != nil {
			if strings.Contains(err.Error(), "semaphore timeout") ||
				strings.Contains(err.Error(), "winerror 121") {
				b.logger.Printf("Semaphore timeout detected, applying brief flow control...")
				time.Sleep(10 * time.Millisecond)
				continue
			}
			b.logger.Printf("Socket->Serial error: %v", err)
			return err
		}

		if len(data) > 0 {
			dataCount++
			noDataCount = 0
			if b.stats != nil {
				b.stats.AddBytesReceived(len(data))
			}
			if b.config.Config.Debug {
				b.logger.Printf("Socket->Serial #%d: %d bytes", dataCount, len(data))
			}
			if _, err := serialTransport.Write(data); err != nil {
				return err
			}
		} else {
			if !socketTransport.IsConnected() {
				b.logger.Printf("Socket closed, ending bridge")
				return nil
			}

			noDataCount++
			if noDataCount%1000 == 0 {
				b.logger.Printf("No socket data for %.1f seconds", float64(noDataCount)/1000.0)
			}
			time.Sleep(1 * time.Millisecond)
		}
	}
}

// Stop stops the bridge
func (b *PPPBridge) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.running {
		close(b.stopCh)
		b.running = false

		// Stop any playing modem sounds
		if b.emulator != nil {
			b.emulator.StopSounds()
		}

		// Close the serial transport to unblock any reads
		if b.serialTransport != nil {
			b.serialTransport.Close()
		}
	}
}

// IsRunning returns true if the bridge is running
func (b *PPPBridge) IsRunning() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.running
}
