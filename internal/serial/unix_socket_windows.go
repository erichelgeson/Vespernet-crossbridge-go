// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

//go:build windows

package serial

import (
	"fmt"
	"time"
)

// UnixSocketConnection is not supported on Windows
type UnixSocketConnection struct{}

// NewUnixSocketConnection returns an error on Windows
func NewUnixSocketConnection(socketPath string, readTimeout, writeTimeout time.Duration) (*UnixSocketConnection, error) {
	return nil, fmt.Errorf("unix sockets are not supported on Windows")
}

func (u *UnixSocketConnection) Read(size int) ([]byte, error)  { return nil, nil }
func (u *UnixSocketConnection) Write(data []byte) (int, error) { return 0, nil }
func (u *UnixSocketConnection) Flush() error                   { return nil }
func (u *UnixSocketConnection) Close() error                   { return nil }
func (u *UnixSocketConnection) IsConnected() bool              { return false }
