// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package modem

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/fogWraith/crossbridge-go/internal/serial"
)

// CommandProcessor handles AT command parsing and responses
type CommandProcessor struct {
	username     string
	password     string
	connectSpeed int
	logger       *log.Logger

	// Modem settings
	echoEnabled            bool
	verboseResponses       bool
	speakerVolume          int
	speakerControl         int
	autoAnswer             int
	compressionEnabled     bool
	errorCorrectionEnabled bool
	dtrAction              int
	dcdAction              int

	// S-registers
	sRegisters map[int]int

	// Connection quality
	signalStrength   int
	lineQuality      int
	connectionType   string
	lastConnectSpeed int

	mu sync.RWMutex
}

// NewCommandProcessor creates a new command processor
func NewCommandProcessor(username, password string, connectSpeed int) *CommandProcessor {
	cp := &CommandProcessor{
		username:         username,
		password:         password,
		connectSpeed:     connectSpeed,
		logger:           log.New(os.Stderr, "[command] ", log.LstdFlags),
		echoEnabled:      true,
		verboseResponses: true,
		speakerVolume:    2,
		speakerControl:   1,
		autoAnswer:       0,
		dtrAction:        2,
		dcdAction:        0,
		sRegisters: map[int]int{
			0:  0,  // Auto-answer ring count
			1:  0,  // Ring counter
			2:  43, // Escape character (+)
			3:  13, // Carriage return character
			4:  10, // Line feed character
			5:  8,  // Backspace character
			6:  2,  // Wait time before dialing
			7:  50, // Connection timeout
			8:  2,  // Comma pause time
			9:  6,  // Carrier detect response time
			10: 14, // Carrier loss timeout
			11: 95, // DTMF tone duration
			12: 50, // Escape guard time
		},
		signalStrength:   85 + randomInt(16),
		lineQuality:      92 + randomInt(9),
		lastConnectSpeed: connectSpeed,
	}
	cp.connectionType = cp.determineConnectionType(connectSpeed)
	return cp
}

// GetEscapeGuardTime returns the escape guard time in seconds from S12 register
func (cp *CommandProcessor) GetEscapeGuardTime() float64 {
	cp.mu.RLock()
	defer cp.mu.RUnlock()

	value, ok := cp.sRegisters[12]
	if !ok {
		value = 50
	}
	if value < 0 {
		value = 0
	}
	return float64(value) / 50.0
}

// IsEchoEnabled returns echo state
func (cp *CommandProcessor) IsEchoEnabled() bool {
	cp.mu.RLock()
	defer cp.mu.RUnlock()
	return cp.echoEnabled
}

// IsCompressionEnabled returns compression state
func (cp *CommandProcessor) IsCompressionEnabled() bool {
	cp.mu.RLock()
	defer cp.mu.RUnlock()
	return cp.compressionEnabled
}

// IsErrorCorrectionEnabled returns error correction state
func (cp *CommandProcessor) IsErrorCorrectionEnabled() bool {
	cp.mu.RLock()
	defer cp.mu.RUnlock()
	return cp.errorCorrectionEnabled
}

// GetConnectionType returns the connection type string
func (cp *CommandProcessor) GetConnectionType() string {
	cp.mu.RLock()
	defer cp.mu.RUnlock()
	return cp.connectionType
}

// SetConnectionQuality updates connection quality metrics
func (cp *CommandProcessor) SetConnectionQuality(signalStrength, lineQuality int, connectionType string) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	cp.signalStrength = signalStrength
	cp.lineQuality = lineQuality
	cp.connectionType = connectionType
}

// SetLastConnectSpeed updates the last connect speed
func (cp *CommandProcessor) SetLastConnectSpeed(speed int) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	cp.lastConnectSpeed = speed
}

func (cp *CommandProcessor) determineConnectionType(speed int) string {
	var choices []string

	switch {
	case speed <= 9600:
		choices = []string{"V.32", "V.22bis", "Bell 212A"}
	case speed <= 14400:
		choices = []string{"V.32bis", "V.17"}
	case speed <= 28800:
		choices = []string{"V.34", "V.FC"}
	case speed <= 33600:
		choices = []string{"V.34+", "K56flex"}
	case speed <= 56000:
		choices = []string{"V.90", "V.92", "PSTN", "Dialup"}
	case speed <= 128000:
		choices = []string{"ISDN", "ISDN-128", "BRI-ISDN"}
	default:
		choices = []string{"ISDN-256"}
	}

	return randomChoice(choices)
}

// ExtractCommand extracts AT command from data
func (cp *CommandProcessor) ExtractCommand(data []byte) string {
	command := strings.TrimSpace(strings.ToUpper(string(data)))
	if strings.HasPrefix(command, "AT") {
		return command
	}
	return ""
}

// ProcessBasicCommand processes a basic AT command
func (cp *CommandProcessor) ProcessBasicCommand(command string, serialTransport *serial.Transport) (bool, error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()

	switch {
	case command == "AT":
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "ATI" || command == "ATI0":
		cp.sendResponse(serialTransport, "VesperNet PPP Bridge v2.0.3")
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "ATI1":
		cp.sendResponse(serialTransport, "VesperNet Bridge ROM v2.0")
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "ATI2":
		cp.sendResponse(serialTransport, "ROM checksum: A5B2C3D4")
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "ATI3":
		cp.sendResponse(serialTransport, fmt.Sprintf("VesperNet PPP Bridge v2.0.3 - Signal: %d%%", cp.signalStrength))
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "ATI4":
		cp.sendResponse(serialTransport, "VesperNet Bridge - Enhanced Hayes Compatible")
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "ATZ" || command == "ATZ0":
		cp.resetModemSettings()
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "ATE0":
		cp.echoEnabled = false
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "ATE1":
		cp.echoEnabled = true
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "ATV0":
		cp.verboseResponses = false
		return true, cp.sendResponse(serialTransport, "0")

	case command == "ATV1":
		cp.verboseResponses = true
		return true, cp.sendResponse(serialTransport, "OK")

	case strings.HasPrefix(command, "ATM"):
		volume := "1"
		if len(command) > 3 {
			volume = command[3:]
		}
		val, err := strconv.Atoi(volume)
		if err != nil {
			return false, cp.sendResponse(serialTransport, "ERROR")
		}
		cp.speakerControl = val
		return true, cp.sendResponse(serialTransport, "OK")

	case strings.HasPrefix(command, "ATL"):
		volume := "2"
		if len(command) > 3 {
			volume = command[3:]
		}
		val, err := strconv.Atoi(volume)
		if err != nil {
			return false, cp.sendResponse(serialTransport, "ERROR")
		}
		cp.speakerVolume = val
		return true, cp.sendResponse(serialTransport, "OK")

	case strings.HasPrefix(command, "ATS"):
		return cp.handleSRegisterCommand(command, serialTransport)

	case strings.HasPrefix(command, "ATA"):
		return true, cp.sendResponse(serialTransport, "NO CARRIER")

	case strings.HasPrefix(command, "AT&D"):
		setting := "2"
		if len(command) > 4 {
			setting = command[4:]
		}
		val, err := strconv.Atoi(setting)
		if err != nil {
			return false, cp.sendResponse(serialTransport, "ERROR")
		}
		cp.dtrAction = val
		return true, cp.sendResponse(serialTransport, "OK")

	case strings.HasPrefix(command, "AT&C"):
		setting := "1"
		if len(command) > 4 {
			setting = command[4:]
		}
		val, err := strconv.Atoi(setting)
		if err != nil {
			return false, cp.sendResponse(serialTransport, "ERROR")
		}
		cp.dcdAction = val
		return true, cp.sendResponse(serialTransport, "OK")

	case strings.HasPrefix(command, "AT&K"),
		strings.HasPrefix(command, "AT&R"),
		strings.HasPrefix(command, "AT&S"):
		// Flow control - acknowledge but don't implement
		return true, cp.sendResponse(serialTransport, "OK")

	case strings.HasPrefix(command, "AT%C"):
		setting := "0"
		if len(command) > 4 {
			setting = command[4:]
		}
		switch setting {
		case "1":
			cp.compressionEnabled = true
			return true, cp.sendResponse(serialTransport, "OK")
		case "0":
			cp.compressionEnabled = false
			return true, cp.sendResponse(serialTransport, "OK")
		default:
			return false, cp.sendResponse(serialTransport, "ERROR")
		}

	case strings.HasPrefix(command, "AT&Q"):
		setting := "0"
		if len(command) > 4 {
			setting = command[4:]
		}
		switch setting {
		case "5":
			cp.errorCorrectionEnabled = true
			return true, cp.sendResponse(serialTransport, "OK")
		case "0":
			cp.errorCorrectionEnabled = false
			return true, cp.sendResponse(serialTransport, "OK")
		default:
			return false, cp.sendResponse(serialTransport, "ERROR")
		}

	case command == "AT+CSQ":
		rssi := cp.signalStrength / 3
		if rssi > 31 {
			rssi = 31
		}
		cp.sendResponse(serialTransport, fmt.Sprintf("+CSQ: %d,99", rssi))
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "AT+CGMI":
		cp.sendResponse(serialTransport, "VesperNet")
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "AT+CGMM":
		cp.sendResponse(serialTransport, "PPP Bridge v2.0")
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "AT+CGMR":
		cp.sendResponse(serialTransport, "2.0.3")
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "AT&T":
		cp.sendResponse(serialTransport, fmt.Sprintf("Line Quality: %d%%", cp.lineQuality))
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "AT*L":
		cp.sendResponse(serialTransport, fmt.Sprintf("Last connection: %d bps (%s)", cp.lastConnectSpeed, cp.connectionType))
		return true, cp.sendResponse(serialTransport, "OK")

	case command == "AT&F" || command == "AT&F0":
		cp.resetToFactoryDefaults()
		return true, cp.sendResponse(serialTransport, "OK")

	default:
		// Unknown command - return OK for compatibility
		return true, cp.sendResponse(serialTransport, "OK")
	}
}

func (cp *CommandProcessor) sendResponse(serialTransport *serial.Transport, response string) error {
	var formatted string

	if cp.verboseResponses {
		formatted = fmt.Sprintf("\r\n%s\r\n", response)
	} else {
		switch response {
		case "OK":
			formatted = "0\r"
		case "ERROR":
			formatted = "4\r"
		case "NO CARRIER":
			formatted = "3\r"
		case "BUSY":
			formatted = "7\r"
		case "NO DIALTONE":
			formatted = "6\r"
		default:
			formatted = fmt.Sprintf("\r\n%s\r\n", response)
		}
	}

	_, err := serialTransport.Write([]byte(formatted))
	return err
}

func (cp *CommandProcessor) handleSRegisterCommand(command string, serialTransport *serial.Transport) (bool, error) {
	// Remove "ATS" prefix
	rest := command[3:]

	if strings.Contains(rest, "=") {
		// Set register: ATS12=50
		parts := strings.SplitN(rest, "=", 2)
		if len(parts) != 2 {
			return false, cp.sendResponse(serialTransport, "ERROR")
		}

		regNum, err := strconv.Atoi(parts[0])
		if err != nil || regNum < 0 || regNum > 255 {
			return false, cp.sendResponse(serialTransport, "ERROR")
		}

		value, err := strconv.Atoi(parts[1])
		if err != nil {
			return false, cp.sendResponse(serialTransport, "ERROR")
		}

		cp.sRegisters[regNum] = value
		return true, cp.sendResponse(serialTransport, "OK")

	} else if strings.Contains(rest, "?") {
		// Query register: ATS12?
		regStr := strings.TrimSuffix(rest, "?")
		regNum, err := strconv.Atoi(regStr)
		if err != nil {
			return false, cp.sendResponse(serialTransport, "ERROR")
		}

		value, ok := cp.sRegisters[regNum]
		if !ok {
			return false, cp.sendResponse(serialTransport, "ERROR")
		}

		cp.sendResponse(serialTransport, fmt.Sprintf("%03d", value))
		return true, cp.sendResponse(serialTransport, "OK")
	}

	return true, cp.sendResponse(serialTransport, "OK")
}

func (cp *CommandProcessor) resetModemSettings() {
	cp.echoEnabled = true
	cp.verboseResponses = true
	cp.speakerVolume = 2
	cp.speakerControl = 1
	cp.autoAnswer = 0
	cp.dtrAction = 2
	cp.dcdAction = 0
	cp.sRegisters[0] = 0
	cp.sRegisters[7] = 50
	cp.sRegisters[12] = 50
	cp.logger.Printf("Modem settings reset to defaults")
}

func (cp *CommandProcessor) resetToFactoryDefaults() {
	cp.resetModemSettings()
	cp.compressionEnabled = false
	cp.errorCorrectionEnabled = false
	cp.logger.Printf("Modem reset to factory defaults")
}
