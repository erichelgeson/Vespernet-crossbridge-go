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
	"strconv"
	"strings"
)

// CreateConnection creates a serial connection based on the config
func CreateConnection(cfg *Config) (Connection, error) {
	switch cfg.ConnectionType {
	case Physical:
		return NewPhysicalConnection(
			cfg.Device,
			cfg.BaudRate,
			cfg.ReadTimeout,
			cfg.WriteTimeout,
		)

	case UnixSocket:
		socketPath := strings.TrimPrefix(cfg.Device, "unix:")
		return NewUnixSocketConnection(
			socketPath,
			cfg.ReadTimeout,
			cfg.WriteTimeout,
		)

	case TCPSocket:
		tcpAddr := strings.TrimPrefix(cfg.Device, "tcp:")
		parts := strings.Split(tcpAddr, ":")
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid TCP socket format: %s (expected tcp:host:port)", cfg.Device)
		}

		host := parts[0]
		port, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil, fmt.Errorf("invalid port number in TCP socket: %s", cfg.Device)
		}

		return NewTCPSocketConnection(
			host,
			port,
			cfg.ReadTimeout,
			cfg.WriteTimeout,
		)

	default:
		return nil, fmt.Errorf("unsupported connection type: %v", cfg.ConnectionType)
	}
}
