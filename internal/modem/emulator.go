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
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fogWraith/crossbridge-go/internal/logger"
	"github.com/fogWraith/crossbridge-go/internal/serial"
	"github.com/fogWraith/crossbridge-go/internal/stats"
)

// SocketTransportFactory creates socket connections
type SocketTransportFactory func(serverHost string, serverPort int) (SocketConn, error)

// Emulator implements Hayes modem emulation
type Emulator struct {
	config                 *Config
	isWindows              bool
	state                  *ConnectionState
	logger                 *log.Logger
	compression            *Compression
	commandProcessor       *CommandProcessor
	connectionQuality      *ConnectionQuality
	socketTransportFactory SocketTransportFactory
	stats                  *stats.Collector
	soundPlayer            *SoundPlayer
	mu                     sync.RWMutex
}

// NewEmulator creates a new modem emulator
func NewEmulator(cfg *Config, isWindows bool, socketFactory SocketTransportFactory) *Emulator {
	cp := NewCommandProcessor(cfg.Username, cfg.Password, cfg.ConnectSpeed)
	connType := cp.GetConnectionType()

	return &Emulator{
		config:                 cfg,
		isWindows:              isWindows,
		state:                  NewConnectionState(),
		logger:                 log.New(os.Stderr, "[modem] ", log.LstdFlags),
		compression:            NewCompression(),
		commandProcessor:       cp,
		connectionQuality:      NewConnectionQuality(cfg.ConnectSpeed, connType),
		socketTransportFactory: socketFactory,
		soundPlayer:            NewSoundPlayer(cfg.PlaySounds, cfg.SoundVolume, cfg.ConnectSpeed),
	}
}

// StopSounds stops any currently playing modem sounds
func (e *Emulator) StopSounds() {
	if e.soundPlayer != nil {
		e.soundPlayer.Stop()
	}
}

// UpdateConnectionQuality updates the connection quality metrics
func (e *Emulator) UpdateConnectionQuality(updates map[string]interface{}) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if v, ok := updates["signal_strength"].(int); ok {
		e.connectionQuality.SignalStrength = v
		e.commandProcessor.SetConnectionQuality(v, e.connectionQuality.LineQuality, e.connectionQuality.ConnectionType)
	}
	if v, ok := updates["line_quality"].(int); ok {
		e.connectionQuality.LineQuality = v
	}
	if v, ok := updates["connection_type"].(string); ok {
		e.connectionQuality.ConnectionType = v
	}
}

// GetConnectionStats returns connection statistics
func (e *Emulator) GetConnectionStats() map[string]interface{} {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return map[string]interface{}{
		"connection_quality": map[string]interface{}{
			"signal_strength": e.connectionQuality.SignalStrength,
			"line_quality":    e.connectionQuality.LineQuality,
			"error_rate":      e.connectionQuality.ErrorRate,
			"throughput":      e.connectionQuality.Throughput,
			"connection_type": e.connectionQuality.ConnectionType,
		},
		"compression": e.compression.Stats(),
		"modem_settings": map[string]interface{}{
			"echo_enabled":             e.commandProcessor.IsEchoEnabled(),
			"compression_enabled":      e.commandProcessor.IsCompressionEnabled(),
			"error_correction_enabled": e.commandProcessor.IsErrorCorrectionEnabled(),
		},
	}
}

// EmulateModem starts the modem emulation loop
func (e *Emulator) EmulateModem(serialTransport *serial.Transport, serverHost string, serverPort int) error {
	e.logger.Printf("Starting modem emulation")

	return e.commandProcessingLoop(serialTransport, serverHost, serverPort)
}

func (e *Emulator) commandProcessingLoop(serialTransport *serial.Transport, serverHost string, serverPort int) error {
	commandBuffer := make([]byte, 0)

	for serialTransport.IsConnected() {
		if e.state.IsInCommandMode() {
			data, err := serialTransport.Read()
			if err != nil {
				return err
			}
			if len(data) == 0 {
				time.Sleep(1 * time.Millisecond)
				continue
			}

			commandBuffer = append(commandBuffer, data...)

			// Process complete commands
			for {
				crIdx := bytes.IndexByte(commandBuffer, '\r')
				lfIdx := bytes.IndexByte(commandBuffer, '\n')

				var splitIdx int = -1
				if crIdx >= 0 && lfIdx >= 0 {
					if crIdx < lfIdx {
						splitIdx = crIdx
					} else {
						splitIdx = lfIdx
					}
				} else if crIdx >= 0 {
					splitIdx = crIdx
				} else if lfIdx >= 0 {
					splitIdx = lfIdx
				}

				if splitIdx < 0 {
					break
				}

				cmdBytes := commandBuffer[:splitIdx]
				commandBuffer = commandBuffer[splitIdx+1:]

				command := e.commandProcessor.ExtractCommand(cmdBytes)
				if command != "" {
					if err := e.processCommand(command, serialTransport, serverHost, serverPort); err != nil {
						e.logger.Printf("Command processing error: %v", err)
					}
				}
			}

		} else if e.state.IsConnected() {
			// In data mode - bridge PPP data
			if err := e.bridgePPPData(serialTransport); err != nil {
				e.logger.Printf("PPP bridging error: %v", err)
			}
		}

		time.Sleep(1 * time.Millisecond)
	}

	return nil
}

func (e *Emulator) processCommand(command string, serialTransport *serial.Transport, serverHost string, serverPort int) error {
	// Handle dial command
	if strings.HasPrefix(command, "ATDT") || strings.HasPrefix(command, "ATD") {
		return e.handleDialCommand(command, serialTransport, serverHost, serverPort)
	}

	// Handle hangup command
	if strings.HasPrefix(command, "ATH") {
		return e.handleHangupCommand(serialTransport)
	}

	// Handle other commands
	_, err := e.commandProcessor.ProcessBasicCommand(command, serialTransport)
	return err
}

func (e *Emulator) handleHangupCommand(serialTransport *serial.Transport) error {
	e.logger.Printf("Hangup command received")

	socketConn := e.state.GetSocketConn()
	if socketConn != nil {
		socketConn.Close()
		e.state.SetSocketConn(nil)
	}

	e.state.SetConnected(false)
	e.state.SetCommandMode(true)

	_, err := serialTransport.Write([]byte("\r\nOK\r\n"))
	return err
}

func (e *Emulator) handleDialCommand(command string, serialTransport *serial.Transport, serverHost string, serverPort int) error {
	var phoneNumber string
	if strings.HasPrefix(command, "ATDT") && len(command) > 4 {
		phoneNumber = strings.TrimSpace(command[4:])
	} else if strings.HasPrefix(command, "ATD") && len(command) > 3 {
		phoneNumber = strings.TrimSpace(command[3:])
	}

	e.logger.Printf("Dial command: %s", phoneNumber)
	logger.SetStatus(logger.StatusConnecting)
	logger.LogToUI(fmt.Sprintf("Dialing %s...", phoneNumber))

	// Play modem sounds with real phone number (runs in background)
	if e.soundPlayer != nil {
		e.soundPlayer.PlayDialSequence(phoneNumber)
	}

	// Create socket connection using factory
	logger.LogToUI(fmt.Sprintf("Connecting to server %s:%d...", serverHost, serverPort))
	socketTransport, err := e.socketTransportFactory(serverHost, serverPort)
	if err != nil {
		e.logger.Printf("Dial command failed: %v", err)
		logger.LogToUI("Connection failed - NO CARRIER")
		serialTransport.Write([]byte("\r\nNO CARRIER\r\n"))
		return nil
	}
	logger.LogToUI("Server connected")

	// Authenticate
	logger.LogToUI("Authenticating...")
	if ok, err := e.authenticate(socketTransport); !ok || err != nil {
		logger.LogToUI("Authentication failed - NO CARRIER")
		socketTransport.Close()
		serialTransport.Write([]byte("\r\nNO CARRIER\r\n"))
		return nil
	}
	logger.LogToUI("Authentication successful")

	// Send connection sequence
	if err := e.sendConnectionSequence(serialTransport); err != nil {
		socketTransport.Close()
		serialTransport.Write([]byte("\r\nNO CARRIER\r\n"))
		return nil
	}

	// Speed negotiation
	logger.LogToUI("Negotiating connection speed...")
	if ok, err := e.speedNegotiation(socketTransport); !ok || err != nil {
		logger.LogToUI("Speed negotiation failed - NO CARRIER")
		socketTransport.Close()
		serialTransport.Write([]byte("\r\nNO CARRIER\r\n"))
		return nil
	}

	// Connected!
	e.state.SetConnected(true)
	e.state.SetCommandMode(false)
	e.state.SetSocketConn(socketTransport)

	e.logger.Printf("Connection established, switching to data mode")

	return nil
}

func (e *Emulator) authenticate(socketTransport SocketConn) (bool, error) {
	authString := fmt.Sprintf("%s:%s\r\n", e.config.Username, e.config.Password)
	e.logger.Printf("Sending authentication")

	if _, err := socketTransport.Write([]byte(authString)); err != nil {
		return false, err
	}

	time.Sleep(500 * time.Millisecond)

	// Read response with timeout
	response, err := socketTransport.Read(1024)
	if err != nil {
		e.logger.Printf("Authentication timeout, assuming success")
		return true, nil
	}

	if response != nil && bytes.Contains(response, []byte("Authentication failed")) {
		e.logger.Printf("Authentication failed")
		return false, nil
	}

	e.logger.Printf("Authentication successful")
	return true, nil
}

func (e *Emulator) sendConnectionSequence(serialTransport *serial.Transport) error {
	if !e.isWindows {
		serialTransport.Write([]byte("\r\nDialing...\r\n"))
		time.Sleep(100 * time.Millisecond)

		serialTransport.Write([]byte("\r\nRinging...\r\n"))
		time.Sleep(100 * time.Millisecond)

		signalMsg := fmt.Sprintf("\r\nSignal Quality: %d%%\r\n", e.connectionQuality.SignalStrength)
		serialTransport.Write([]byte(signalMsg))
		time.Sleep(100 * time.Millisecond)

		serialTransport.Write([]byte("\r\nCarrier detected\r\n"))
		time.Sleep(100 * time.Millisecond)

		lineMsg := fmt.Sprintf("\r\nLine Quality: %d%%\r\n", e.connectionQuality.LineQuality)
		serialTransport.Write([]byte(lineMsg))
		time.Sleep(100 * time.Millisecond)

		typeMsg := fmt.Sprintf("\r\nConnection Type: %s\r\n", e.connectionQuality.ConnectionType)
		serialTransport.Write([]byte(typeMsg))
		time.Sleep(100 * time.Millisecond)
	}

	// Build CONNECT message
	connectMsg := fmt.Sprintf("\r\nCONNECT %d", e.config.ConnectSpeed)
	if e.commandProcessor.IsCompressionEnabled() {
		connectMsg += " COMPRESSION"
	}
	if e.commandProcessor.IsErrorCorrectionEnabled() {
		connectMsg += " ERROR_CORRECTION"
	}
	connectMsg += "\r\n"

	serialTransport.Write([]byte(connectMsg))

	e.commandProcessor.SetLastConnectSpeed(e.config.ConnectSpeed)
	e.commandProcessor.SetConnectionQuality(
		e.connectionQuality.SignalStrength,
		e.connectionQuality.LineQuality,
		e.connectionQuality.ConnectionType,
	)

	e.logger.Printf("Connection sequence sent - Speed: %d, Quality: %d%%, Type: %s",
		e.config.ConnectSpeed,
		e.connectionQuality.SignalStrength,
		e.connectionQuality.ConnectionType)

	return nil
}

func (e *Emulator) speedNegotiation(socketTransport SocketConn) (bool, error) {
	e.logger.Printf("Waiting for speed negotiation...")

	startTime := time.Now()
	timeout := 10 * time.Second

	for time.Since(startTime) < timeout {
		data, err := socketTransport.Read(1024)
		if err != nil {
			continue
		}

		if len(data) > 0 {
			response := string(data)
			e.logger.Printf("Speed negotiation data: %s", response)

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

							e.logger.Printf("Received speed negotiation: %s bps (%s)", speed, connType)
							e.logger.Printf("Speed negotiation successful: %s bps (%s)", speed, connType)
							e.logger.Printf("Dial successful - DTE: %d, DCE: %s, Negotiated: %s (%s)",
								e.config.BaudRate, speed, speed, connType)

							logger.LogToUI(fmt.Sprintf("Connected at %s bps (%s)", speed, connType))
							return true, nil
						}
					}
				}
			}
		}
	}

	e.logger.Printf("Speed negotiation timeout")
	return false, nil
}

func (e *Emulator) bridgePPPData(serialTransport *serial.Transport) error {
	socketTransport := e.state.GetSocketConn()
	if socketTransport == nil {
		e.logger.Printf("No socket connection available for PPP bridging")
		e.state.SetConnected(false)
		e.state.SetCommandMode(true)
		return nil
	}

	e.logger.Printf("Starting PPP data bridging")
	logger.LogToUI("PPP session active - bridging data...")
	logger.SetStatus(logger.StatusConnected)

	if !socketTransport.IsConnected() {
		e.logger.Printf("Socket connection lost before PPP bridging")
		logger.LogToUI("Connection lost")
		logger.SetStatus(logger.StatusDisconnected)
		e.state.SetConnected(false)
		e.state.SetCommandMode(true)
		return nil
	}

	// Initialize stats collector
	e.stats = stats.NewCollector()
	e.stats.SetLogCallback(logger.LogToUI)
	e.stats.SetActivityCallback(logger.TriggerActivity)
	e.stats.SetStatsCallback(logger.UpdateStats)
	e.stats.Start()
	defer e.stats.Stop()

	// Enable compression if configured
	if e.commandProcessor.IsCompressionEnabled() {
		e.compression.Enable(1)
	}

	// Create done channels for bridging goroutines
	serialDone := make(chan error, 1)
	socketDone := make(chan error, 1)

	// Start bridging goroutines
	go func() {
		serialDone <- e.bridgeSerialToSocket(serialTransport, socketTransport)
	}()

	go func() {
		socketDone <- e.bridgeSocketToSerial(socketTransport, serialTransport)
	}()

	// Wait for either bridge to complete
	select {
	case err := <-serialDone:
		e.logger.Printf("Serial to socket bridge ended: %v", err)
	case err := <-socketDone:
		e.logger.Printf("Socket to serial bridge ended: %v", err)
	}

	// Clean up
	if e.state.IsInCommandMode() {
		e.logger.Printf("PPP data bridging ended - returning to command mode")
		logger.LogToUI("Returning to command mode")
		logger.SetStatus(logger.StatusConnecting) // Back to yellow while in command mode
	} else {
		e.logger.Printf("PPP data bridging ended - disconnecting")
		logger.LogToUI("Connection ended - NO CARRIER")
		logger.SetStatus(logger.StatusDisconnected)
		e.state.SetConnected(false)
		e.state.SetCommandMode(true)
		socketTransport.Close()
		serialTransport.Write([]byte("\r\nNO CARRIER\r\n"))
	}

	return nil
}

func (e *Emulator) bridgeSerialToSocket(serialTransport *serial.Transport, socketTransport SocketConn) error {
	e.logger.Printf("Starting serial to socket bridge")

	escapeHandler := NewS12Handler(e.commandProcessor)
	dataCount := 0
	noDataCount := 0

	for e.state.IsConnected() {
		data, err := serialTransport.Read()
		if err != nil {
			return err
		}

		now := time.Now()

		if len(data) > 0 {
			dataCount++
			noDataCount = 0

			// Check for escape sequence
			processedData, escapeTriggered := escapeHandler.HandleData(data, now)
			if escapeTriggered {
				e.logger.Printf("Escape sequence detected - entering command mode")
				e.state.SetCommandMode(true)
				e.state.SetConnected(false)
				return nil
			}

			if len(processedData) == 0 {
				continue
			}

			// Compress if enabled
			compressedData, _ := e.compression.Compress(processedData)

			// Track stats
			if e.stats != nil {
				e.stats.AddBytesSent(len(compressedData))
			}

			if e.config.Debug {
				e.logger.Printf("Serial->Socket #%d: %d bytes -> %d bytes",
					dataCount, len(processedData), len(compressedData))
			}

			if _, err := socketTransport.Write(compressedData); err != nil {
				return err
			}
		} else {
			// Check for escape during idle
			if escapeHandler.HandleIdle(now) {
				e.logger.Printf("Escape sequence detected - entering command mode")
				e.state.SetCommandMode(true)
				e.state.SetConnected(false)
				return nil
			}

			noDataCount++
			if noDataCount%3000 == 0 {
				e.logger.Printf("No serial data for %.1f seconds", float64(noDataCount)/1000.0)
			}
			time.Sleep(1 * time.Millisecond)
		}
	}

	return nil
}

func (e *Emulator) bridgeSocketToSerial(socketTransport SocketConn, serialTransport *serial.Transport) error {
	e.logger.Printf("Starting socket to serial bridge")

	dataCount := 0
	noDataCount := 0

	for e.state.IsConnected() {
		data, err := socketTransport.Read(0)
		if err != nil {
			return err
		}

		if len(data) > 0 {
			dataCount++
			noDataCount = 0

			// Track stats (use original data size before decompression)
			if e.stats != nil {
				e.stats.AddBytesReceived(len(data))
			}

			// Decompress if needed
			decompressedData, _ := e.compression.Decompress(data)

			if e.config.Debug {
				e.logger.Printf("Socket->Serial #%d: %d bytes -> %d bytes",
					dataCount, len(data), len(decompressedData))
			}

			if _, err := serialTransport.Write(decompressedData); err != nil {
				return err
			}
		} else {
			if !socketTransport.IsConnected() {
				e.logger.Printf("Socket closed, ending bridge")
				e.state.SetConnected(false)
				return nil
			}

			noDataCount++
			if noDataCount%1000 == 0 {
				e.logger.Printf("No socket data for %.1f seconds", float64(noDataCount)/1000.0)
			}
			time.Sleep(1 * time.Millisecond)
		}
	}

	return nil
}
