// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package serial

import (
	"strings"
	"time"
)

// ConnectionType represents the type of serial connection
type ConnectionType int

const (
	Physical ConnectionType = iota
	UnixSocket
	TCPSocket
)

func (ct ConnectionType) String() string {
	switch ct {
	case Physical:
		return "physical"
	case UnixSocket:
		return "unix_socket"
	case TCPSocket:
		return "tcp_socket"
	default:
		return "unknown"
	}
}

// Connection is the interface for all serial connection types
type Connection interface {
	Read(size int) ([]byte, error)
	Write(data []byte) (int, error)
	Flush() error
	Close() error
	IsConnected() bool
}

// Config holds configuration for a serial connection
type Config struct {
	Device         string
	BaudRate       int
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	ConnectionType ConnectionType
}

// DetectConnectionType determines the connection type from device string
func DetectConnectionType(device string) ConnectionType {
	switch {
	case strings.HasPrefix(device, "unix:"):
		return UnixSocket
	case strings.HasPrefix(device, "tcp:"):
		return TCPSocket
	default:
		return Physical
	}
}
