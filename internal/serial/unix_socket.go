// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

//go:build !windows

package serial

import (
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"
)

// UnixSocketConnection wraps a Unix domain socket as a serial connection
type UnixSocketConnection struct {
	socketPath   string
	readTimeout  time.Duration
	writeTimeout time.Duration
	conn         net.Conn
	logger       *log.Logger
	mu           sync.Mutex
	closed       bool
}

// NewUnixSocketConnection creates a new Unix socket connection
func NewUnixSocketConnection(socketPath string, readTimeout, writeTimeout time.Duration) (*UnixSocketConnection, error) {
	u := &UnixSocketConnection{
		socketPath:   socketPath,
		readTimeout:  readTimeout,
		writeTimeout: writeTimeout,
		logger:       log.New(os.Stderr, "[unix-serial] ", log.LstdFlags),
	}

	if err := u.connect(); err != nil {
		return nil, err
	}

	return u, nil
}

func (u *UnixSocketConnection) connect() error {
	// Check if socket path exists
	if _, err := os.Stat(u.socketPath); os.IsNotExist(err) {
		return fmt.Errorf("unix socket path does not exist: %s", u.socketPath)
	}

	conn, err := net.DialTimeout("unix", u.socketPath, 30*time.Second)
	if err != nil {
		return fmt.Errorf("failed to connect to Unix socket %s: %w", u.socketPath, err)
	}

	u.conn = conn
	u.logger.Printf("Unix socket serial connection opened: %s", u.socketPath)

	return nil
}

// Read reads data from the Unix socket
func (u *UnixSocketConnection) Read(size int) ([]byte, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if u.conn == nil || u.closed {
		return nil, nil
	}

	// Set read deadline
	u.conn.SetReadDeadline(time.Now().Add(u.readTimeout))

	buf := make([]byte, size)
	n, err := u.conn.Read(buf)
	if err != nil {
		// Check for timeout (not an error, just no data)
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			// Also check if socket file still exists
			if _, statErr := os.Stat(u.socketPath); os.IsNotExist(statErr) {
				u.logger.Printf("Unix socket file removed, connection lost")
				u.closeInternal()
				return nil, nil
			}
			return nil, nil
		}
		// Connection closed by remote
		if err.Error() == "EOF" {
			u.logger.Printf("Unix socket connection closed by remote")
			u.closeInternal()
			return nil, nil
		}
		u.logger.Printf("Unix socket connection error: %v", err)
		u.closeInternal()
		return nil, nil
	}

	if n == 0 {
		return nil, nil
	}

	return buf[:n], nil
}

// Write writes data to the Unix socket
func (u *UnixSocketConnection) Write(data []byte) (int, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if u.conn == nil || u.closed {
		return 0, nil
	}

	// Set write deadline
	u.conn.SetWriteDeadline(time.Now().Add(u.writeTimeout))

	n, err := u.conn.Write(data)
	if err != nil {
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			u.logger.Printf("Unix socket write timeout after %v", u.writeTimeout)
			return 0, nil
		}
		u.logger.Printf("Unix socket write error: %v", err)
		u.closeInternal()
		return 0, nil
	}

	return n, nil
}

// Flush is a no-op for Unix sockets
func (u *UnixSocketConnection) Flush() error {
	return nil
}

// Close closes the Unix socket
func (u *UnixSocketConnection) Close() error {
	u.mu.Lock()
	defer u.mu.Unlock()

	return u.closeInternal()
}

func (u *UnixSocketConnection) closeInternal() error {
	if u.conn != nil && !u.closed {
		err := u.conn.Close()
		u.closed = true
		u.conn = nil
		u.logger.Printf("Unix socket serial connection closed")
		return err
	}
	return nil
}

// IsConnected returns true if the connection is open
func (u *UnixSocketConnection) IsConnected() bool {
	u.mu.Lock()
	defer u.mu.Unlock()

	if u.conn == nil || u.closed {
		return false
	}

	// Check if socket file still exists
	if _, err := os.Stat(u.socketPath); os.IsNotExist(err) {
		u.logger.Printf("Unix socket file no longer exists")
		u.closeInternal()
		return false
	}

	return true
}
